package advisor

import (
	"slices"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/planner"
)

func TestInspectArguments(t *testing.T) {
	checks, err := parseInspect("inspect", `{"checks":["pods","events"]}`)
	if err != nil || !slices.Equal(checks, []planner.Kind{planner.Pods, planner.Events}) {
		t.Fatal(checks, err)
	}
	if _, err := parseInspect("scale", `{"checks":["git"]}`); err == nil {
		t.Fatal("unknown function accepted")
	}
	for _, args := range []string{
		`{}`, `null`, `{"checks":[]}`, `{"checks":null}`, `{"checks":["change"]}`, `{"checks":["events"]}`,
		`{"checks":["git","docker --context prod"]}`, `{"CHECKS":["pods"]}`,
		`{"checks":["pods"],"context":"prod"}`, `{"checks":["pods"],"checks":["docker"]}`,
		`{"checks":["disk"],"host":"prod"}`, `{"checks":["service"],"service":"other.service"}`,
		`{"checks":["pressure"],"command":"uptime"}`, `{"checks":["ssh"]}`,
		`{"checks":["git"]} {}`, `{"checks":["git"]`, `{"checks":[null]}`,
	} {
		if _, err := parseInspect("inspect", args); err == nil {
			t.Errorf("invalid arguments accepted: %s", args)
		}
	}
}
