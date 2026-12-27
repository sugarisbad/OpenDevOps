package agentwire

import (
	"encoding/json"
	"regexp"
)

type Target struct{ Alias, ID string }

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
		if !aliasRE.MatchString(t.Alias) || !idRE64.MatchString(t.ID) || seen[t.ID] || seen[t.Alias] {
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
func WatchResult(s string) bool {
	return s == "unavailable" || s == "identity-changed" || ValidSummary("deployment", s)
}
