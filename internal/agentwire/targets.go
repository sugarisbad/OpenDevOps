package agentwire

import (
	"encoding/json"
	"regexp"
)

type Target struct {
	Alias, ID string
	Kind      string `json:",omitempty"`
}

func (t Target) Operation() string {
	if t.Kind == "" {
		return "watch-deployment"
	}
	return "watch-" + t.Kind
}
func IsWatch(k string) bool {
	switch k {
	case "watch-deployment", "watch-helm", "watch-compose", "watch-systemd", "watch-terraform", "watch-opentofu", "watch-ansible", "watch-ci", "watch-github", "watch-yc":
		return true
	}
	return false
}
func Allowed(ts []Target, id, k string) string {
	for _, t := range ts {
		if t.ID == id && t.Operation() == k {
			return t.Alias
		}
	}
	return ""
}

var aliasRE = regexp.MustCompile("^[a-z][a-z0-9-]{0,23}$")
var idRE64 = regexp.MustCompile("^[a-f0-9]{64}$")

func Inventory(raw string) ([]Target, bool) {
	if raw == "" {
		return nil, true
	}
	var ts []Target
	if len(raw) > 1024 || json.Unmarshal([]byte(raw), &ts) != nil || len(ts) < 1 || len(ts) > 8 {
		return nil, false
	}
	canonical, _ := json.Marshal(ts)
	seen := map[string]bool{}
	for _, t := range ts {
		if !IsWatch(t.Operation()) || !aliasRE.MatchString(t.Alias) || !idRE64.MatchString(t.ID) || seen[t.ID] || seen[t.Alias] {
			return nil, false
		}
		seen[t.ID] = true
		seen[t.Alias] = true
	}
	return ts, string(canonical) == raw
}
func Lookup(ts []Target, id string) string {
	for _, t := range ts {
		if t.ID == id {
			return t.Alias
		}
	}
	return ""
}
func WatchResult(kind, s string) bool {
	if !IsWatch(kind) {
		return false
	}
	if s == "unavailable" || s == "identity-changed" {
		return true
	}
	if kind == "watch-yc" {
		return s == "RUNNING/HEALTHY" || s == "degraded" || s == "unknown"
	}
	if kind == "watch-github" {
		switch s {
		case "success", "failure", "cancelled", "pending", "unknown":
			return true
		}
		return false
	}
	return s == "unavailable" || s == "identity-changed" || ValidSummary(kind[6:], s)
}
