package analysis

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// LinuxCheck retains only known systemd states or measurements from one check.
type LinuxCheck struct {
	Kind        string   `json:"kind"`
	LoadState   string   `json:"load_state,omitempty"`
	ActiveState string   `json:"active_state,omitempty"`
	UsedPercent *int     `json:"used_percent,omitempty"`
	CPU         *float64 `json:"cpu_avg60,omitempty"`
	Memory      *float64 `json:"memory_avg60,omitempty"`
	IO          *float64 `json:"io_avg60,omitempty"`
}

// The kernel prints PSI averages as percentages with two decimal places.
const psiAverage = `(?:[0-9]{1,2}\.[0-9]{2}|100\.00)`

var (
	linuxLoad     = regexp.MustCompile(`^LoadState=(stub|loaded|not-found|bad-setting|error|merged|masked)$`)
	linuxActive   = regexp.MustCompile(`^ActiveState=(active|reloading|inactive|failed|activating|deactivating|maintenance|refreshing)$`)
	linuxDFHeader = regexp.MustCompile(`^Filesystem[ \t]+1024-blocks[ \t]+Used[ \t]+Available[ \t]+Capacity[ \t]+Mounted on$`)
	linuxDFRow    = regexp.MustCompile(`^[!-~]+[ \t]+([0-9]+)[ \t]+([0-9]+)[ \t]+(-?[0-9]+)[ \t]+([0-9]+)%[ \t]+/$`)
	linuxPressure = regexp.MustCompile(`^/proc/pressure/(cpu|memory|io):some avg10=` + psiAverage +
		` avg60=(` + psiAverage + `) avg300=` + psiAverage + ` total=([0-9]+)$`)
)

// ParseLinux validates a complete command response. Never include remote text
// in errors, including conversion errors that quote the offending field.
func ParseLinux(kind, raw string) (LinuxCheck, error) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.SplitN(strings.TrimSuffix(raw, "\n"), "\n", 4)
	invalid := errors.New("invalid or incomplete Linux check output")
	s := LinuxCheck{Kind: kind}
	switch kind {
	case "service":
		if len(lines) != 2 {
			return LinuxCheck{}, invalid
		}
		if strings.HasPrefix(lines[0], "ActiveState=") {
			lines[0], lines[1] = lines[1], lines[0]
		}
		load, active := linuxLoad.FindStringSubmatch(lines[0]), linuxActive.FindStringSubmatch(lines[1])
		if load == nil || active == nil {
			return LinuxCheck{}, invalid
		}
		s.LoadState, s.ActiveState = load[1], active[1]
	case "disk":
		if len(lines) != 2 || !linuxDFHeader.MatchString(lines[0]) {
			return LinuxCheck{}, invalid
		}
		row := linuxDFRow.FindStringSubmatch(lines[1])
		if row == nil {
			return LinuxCheck{}, invalid
		}
		// Reserved blocks can make Available negative and Capacity exceed 100%.
		for _, blocks := range row[1:4] {
			if _, err := strconv.ParseUint(strings.TrimPrefix(blocks, "-"), 10, 64); err != nil {
				return LinuxCheck{}, invalid
			}
		}
		used, err := strconv.Atoi(row[4])
		if err != nil {
			return LinuxCheck{}, invalid
		}
		s.UsedPercent = &used
	case "pressure":
		if len(lines) != 3 {
			return LinuxCheck{}, invalid
		}
		for _, line := range lines {
			row := linuxPressure.FindStringSubmatch(line)
			if row == nil {
				return LinuxCheck{}, invalid
			}
			if _, err := strconv.ParseUint(row[3], 10, 64); err != nil {
				return LinuxCheck{}, invalid
			}
			avg, err := strconv.ParseFloat(row[2], 64)
			if err != nil {
				return LinuxCheck{}, invalid
			}
			switch row[1] {
			case "cpu":
				s.CPU = &avg
			case "memory":
				s.Memory = &avg
			case "io":
				s.IO = &avg
			}
		}
		// Exactly three rows must cover three distinct resources.
		if s.CPU == nil || s.Memory == nil || s.IO == nil {
			return LinuxCheck{}, invalid
		}
	default:
		return LinuxCheck{}, errors.New("unsupported Linux check")
	}
	return s, nil
}

func (s LinuxCheck) Findings() []Finding {
	var id, action string
	switch s.Kind {
	case "service":
		if s.LoadState != "loaded" || s.ActiveState != "active" {
			id = "LNX001"
			action = "Check the unit definition, dependencies and recent journal entries for startup failures."
		}
	case "disk":
		if s.UsedPercent != nil && *s.UsedPercent >= 90 {
			id = "LNX002"
			action = "Identify growing directories on the root filesystem and review log retention and available capacity."
		}
	case "pressure":
		if (s.CPU != nil && *s.CPU >= 50) || (s.Memory != nil && *s.Memory >= 10) || (s.IO != nil && *s.IO >= 10) {
			id = "LNX003"
			action = "Compare CPU, memory and I/O stalls with workload demand and resource limits over the same minute."
		}
	}
	if id == "" {
		return nil
	}
	return []Finding{{ID: id, Issue: summaryTitles[id], Action: action}}
}
