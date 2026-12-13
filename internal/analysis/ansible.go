package analysis

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

// AnsibleSummary counts tasks, including unchanged tasks in Tasks. A task
// can contribute to more than one status, but only once per status.
type AnsibleSummary struct {
	Tasks       int           `json:"tasks"`
	Changed     int           `json:"changed"`
	Failed      int           `json:"failed"`
	Unreachable int           `json:"unreachable"`
	Issues      []AnsibleTask `json:"issues"`
}

// AnsibleTask counts affected hosts for one task in report order.
type AnsibleTask struct {
	Name        string `json:"name"`
	Changed     int    `json:"changed"`
	Failed      int    `json:"failed"`
	Unreachable int    `json:"unreachable"`
}

// Unlike a plain bool, a flag rejects an explicit null instead of silently
// treating an unknown outcome as a successful check.
type ansibleFlag bool

func (f *ansibleFlag) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "true":
		*f = true
	case "false":
		*f = false
	default:
		return errors.New("expected a boolean Ansible flag")
	}
	return nil
}

type ansiblePrivacy struct {
	NoLog         ansibleFlag     `json:"no_log"`
	InternalNoLog ansibleFlag     `json:"_ansible_no_log"`
	Censored      json.RawMessage `json:"censored"`
}

func (p ansiblePrivacy) hidden() bool {
	return bool(p.NoLog || p.InternalNoLog) || p.Censored != nil
}

// Loop items can be censored independently. Modules may also use results for
// arbitrary data, so keep only the privacy decision and fail closed on it.
type ansibleLoop struct{ hidden bool }

func (l *ansibleLoop) UnmarshalJSON(data []byte) error {
	var items []ansiblePrivacy
	if json.Unmarshal(data, &items) != nil {
		l.hidden = true
		return nil
	}
	for _, item := range items {
		if item.hidden() {
			l.hidden = true
			break
		}
	}
	return nil
}

type ansibleHost struct {
	ansiblePrivacy
	Changed     ansibleFlag `json:"changed"`
	Failed      ansibleFlag `json:"failed"`
	Unreachable ansibleFlag `json:"unreachable"`
	Results     ansibleLoop `json:"results"`
}

type ansibleEntry struct {
	ansiblePrivacy
	Task struct {
		ansiblePrivacy
		Name string `json:"name"`
	} `json:"task"`
	Hosts map[string]*ansibleHost `json:"hosts"`
}

// Ansible reads an ansible.posix.json callback report. Only host-level flags
// count; loop items and play recap totals would double-count some outcomes.
func Ansible(raw string) (*AnsibleSummary, error) {
	var report struct {
		Plays []struct {
			Tasks []ansibleEntry `json:"tasks"`
		} `json:"plays"`
	}
	invalid := errors.New("expected ansible.posix.json with plays, named tasks and host results")
	if json.Unmarshal([]byte(raw), &report) != nil {
		return nil, invalid
	}

	s := &AnsibleSummary{Issues: []AnsibleTask{}}
	for _, play := range report.Plays {
		if play.Tasks == nil {
			return nil, invalid
		}
		for _, entry := range play.Tasks {
			if strings.TrimSpace(entry.Task.Name) == "" || len(entry.Hosts) == 0 {
				return nil, invalid
			}
			s.Tasks++
			var issue AnsibleTask
			hidden := entry.hidden() || entry.Task.hidden()
			for host, result := range entry.Hosts {
				if strings.TrimSpace(host) == "" || result == nil {
					return nil, invalid
				}
				hidden = hidden || result.hidden() || result.Results.hidden
				if result.Changed {
					issue.Changed++
				}
				if result.Failed {
					issue.Failed++
				}
				if result.Unreachable {
					issue.Unreachable++
				}
			}
			if issue.Changed+issue.Failed+issue.Unreachable == 0 {
				continue
			}
			if issue.Changed > 0 {
				s.Changed++
			}
			if issue.Failed > 0 {
				s.Failed++
			}
			if issue.Unreachable > 0 {
				s.Unreachable++
			}
			issue.Name = "[redacted]"
			if !hidden {
				issue.Name = entry.displayName()
			}
			s.Issues = append(s.Issues, issue)
		}
	}
	if s.Tasks == 0 {
		return nil, invalid
	}
	return s, nil
}

func (e ansibleEntry) displayName() string {
	name := e.Task.Name
	if strings.Contains(name, "{{") || strings.Contains(name, "{%") || strings.Contains(name, "{#") {
		return "[redacted]"
	}
	// A templated name may already contain an inventory hostname.
	for _, word := range strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("._-", r)
	}) {
		if e.Hosts[word] != nil || e.Hosts[strings.TrimSuffix(word, ".")] != nil {
			return "[redacted]"
		}
	}
	const limit = 120
	var display []rune
	for _, r := range name {
		if !unicode.IsPrint(r) {
			r = ' '
		}
		if len(display) == limit {
			display[limit-1] = '…'
			break
		}
		display = append(display, r)
	}
	return strings.TrimSpace(string(display))
}
