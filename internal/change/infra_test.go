package change

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestInfraProjectApproval(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(name, dir)
	}
	t.Setenv("PATH", "")
	s := source.InfraSpec{Cloud: "aws", Mode: "k3s", Account: "123456789012", Region: "us-east-1",
		Name: "my-demo", Workers: 2, AdminCIDR: "203.0.113.8/32", Version: "v1.34.3+k3s1", NodeHourlyCents: 10,
		Output: filepath.Join(dir, "project")}
	run := func(want string, answer func(string) string) DeliveryResult {
		t.Helper()
		var review []string
		r, err := Infra(t.Context(), s, func(_ context.Context, id string) string {
			got := strings.Join(review, "\n")
			if !strings.Contains(got, s.Estimate()) || !strings.Contains(got, "--- main.tf") || !strings.Contains(got, "--- bootstrap.yml") {
				t.Fatal("incomplete file or cost review")
			}
			return answer(id)
		}, func(line string) { review = append(review, line) })
		if r.Status != want || (err == nil) != (want == "exported") {
			t.Fatalf("want %s, got %s: %v", want, r.Status, err)
		}
		return r
	}
	first := run("declined", func(string) string { return "yes" })
	run("declined", func(string) string { return first.PlanID })
	if _, err := os.Stat(s.Output); !os.IsNotExist(err) {
		t.Fatal("unapproved export")
	}
	run("write_failed", func(id string) string {
		if err := os.Mkdir(s.Output, 0700); err != nil {
			t.Fatal(err)
		}
		return id
	})
	run("read_failed", func(string) string { t.Fatal("existing directory reached approval"); return "" })
	s.Output = filepath.Join(dir, "fresh")
	r := run("exported", func(id string) string { return id })
	for name, want := range r.Files {
		data, err := os.ReadFile(filepath.Join(s.Output, name))
		if err != nil || string(data) != want {
			t.Fatal(name, err)
		}
	}
	path, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(filepath.Dir(path), auditName))
	if err != nil || strings.Contains(string(log), s.Account) || strings.Contains(string(log), s.AdminCIDR) || !strings.Contains(string(log), `"operation":"infra-export"`) {
		t.Fatal("unexpected project audit", err)
	}
}
