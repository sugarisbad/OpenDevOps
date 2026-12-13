package analysis

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestLinuxFixtures(t *testing.T) {
	for _, tc := range []struct{ scenario, kind, report, id string }{
		{"incident", "service", `{"kind":"service","load_state":"loaded","active_state":"failed"}`, "LNX001"},
		{"incident", "disk", `{"kind":"disk","used_percent":95}`, "LNX002"},
		{"incident", "pressure", `{"kind":"pressure","cpu_avg60":63.2,"memory_avg60":12.5,"io_avg60":15.3}`, "LNX003"},
		{"healthy", "service", `{"kind":"service","load_state":"loaded","active_state":"active"}`, ""},
		{"healthy", "disk", `{"kind":"disk","used_percent":40}`, ""},
		{"healthy", "pressure", `{"kind":"pressure","cpu_avg60":1.2,"memory_avg60":0,"io_avg60":0.1}`, ""},
	} {
		t.Run(tc.scenario+"/"+tc.kind, func(t *testing.T) {
			raw, err := os.ReadFile("../../examples/linux/" + tc.scenario + "/" + tc.kind + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			s, err := ParseLinux(tc.kind, string(raw))
			if err != nil {
				t.Fatal(err)
			}
			if data, err := json.Marshal(s); err != nil || string(data) != tc.report {
				t.Fatalf("unexpected report: %s, %v", data, err)
			}
			got := s.Findings()
			if tc.id == "" {
				if len(got) != 0 {
					t.Fatalf("unexpected findings: %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].ID != tc.id || got[0].Issue == "" || got[0].Issue != RuleTitle(tc.id) ||
				got[0].Action == "" || got[0].Resource != "" || got[0].File != "" || strings.Contains(got[0].Action, "synthetic-private") {
				t.Fatalf("expected one generic %s finding, got %+v", tc.id, got)
			}
		})
	}
}

const linuxTestHeader = "Filesystem 1024-blocks Used Available Capacity Mounted on\n"

// Out of order, with high short and long averages but avg60 just below each threshold.
const linuxTestPressure = `/proc/pressure/io:some avg10=100.00 avg60=9.98 avg300=22.00 total=12345678
/proc/pressure/cpu:some avg10=63.00 avg60=49.99 avg300=50.00 total=98765432
/proc/pressure/memory:some avg10=15.00 avg60=9.99 avg300=11.00 total=7654321`

func TestLinuxThresholds(t *testing.T) {
	for _, tc := range []struct {
		name, kind, raw string
		count           int
	}{
		{"not loaded", "service", "ActiveState=active\r\nLoadState=masked\r\n", 1},
		{"not active", "service", "LoadState=loaded\nActiveState=activating", 1},
		{"both unhealthy", "service", "LoadState=not-found\nActiveState=inactive", 1},
		{"below capacity", "disk", linuxTestHeader + "overlay 100 89 11 89% /", 0},
		{"at capacity threshold", "disk", linuxTestHeader + "overlay 100 90 10 90% /", 1},
		{"reserved blocks", "disk", linuxTestHeader + "/dev/root 110 101 -1 101% /", 1},
		{"below pressure thresholds", "pressure", linuxTestPressure, 0},
		{"cpu", "pressure", strings.Replace(linuxTestPressure, "49.99", "50.00", 1), 1},
		{"memory", "pressure", strings.Replace(linuxTestPressure, "=9.99", "=10.00", 1), 1},
		{"io", "pressure", strings.Replace(linuxTestPressure, "9.98", "10.00", 1), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := ParseLinux(tc.kind, tc.raw)
			if err != nil || len(s.Findings()) != tc.count {
				t.Fatalf("got %+v, %v; want %d findings", s.Findings(), err, tc.count)
			}
		})
	}
}

func TestLinuxRejectsInvalidOutput(t *testing.T) {
	const service = "LoadState=loaded\nActiveState=active"
	const disk = linuxTestHeader + "/dev/synthetic-private 100 90 10 90% /"
	for _, tc := range []struct{ kind, raw string }{
		{"synthetic-private", service},
		{"service", ""},
		{"service", "LoadState=loaded"},
		{"service", "LoadState=loaded\nLoadState=masked"},
		{"service", "ActiveState=active\nActiveState=failed"},
		{"service", "LoadState=synthetic-private\nActiveState=active"},
		{"service", "LoadState=loaded\nActiveState=synthetic-private"},
		{"service", service + "\nUnit=synthetic-private"},
		{"service", service + "\n\n"},
		{"disk", linuxTestHeader},
		{"disk", strings.Replace(disk, "1024-blocks", "512-blocks", 1)},
		{"disk", disk + "var"},
		{"disk", disk + "\noverlay 100 90 10 90% /"},
		{"disk", strings.Replace(disk, "100", "NaN", 1)},
		{"disk", strings.Replace(disk, " 90 ", " -90 ", 1)},
		{"disk", strings.Replace(disk, " 10 ", " 1.0 ", 1)},
		{"disk", strings.Replace(disk, "90%", "90", 1)},
		{"disk", strings.Replace(disk, "90%", "-1%", 1)},
		{"disk", strings.Replace(disk, "90%", "90.5%", 1)},
		{"disk", strings.Replace(disk, "90%", "18446744073709551616%", 1)},
		{"disk", strings.Replace(disk, "private", "private\x1b", 1)},
		{"pressure", strings.SplitN(linuxTestPressure, "\n", 2)[1]},
		{"pressure", linuxTestPressure + "\nsynthetic-private"},
		{"pressure", strings.Replace(linuxTestPressure, "memory", "cpu", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "/proc", "/synthetic-private", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "some", "full", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "avg10", "avg60", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "100.00", "100.01", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "49.99", "NaN", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "49.99", "+Inf", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "49.99", "1e2", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "11.00", "-1.00", 1)},
		{"pressure", strings.Replace(linuxTestPressure, " total=7654321", "", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "7654321", "18446744073709551616", 1)},
		{"pressure", strings.Replace(linuxTestPressure, "7654321", "synthetic-private", 1)},
	} {
		got, err := ParseLinux(tc.kind, tc.raw)
		if err == nil || got != (LinuxCheck{}) || strings.Contains(err.Error(), "synthetic-private") {
			t.Errorf("expected empty check and generic error for %q: %+v, %v", tc.raw, got, err)
		}
	}
}
