package taskapi

import (
	"encoding/json"
	"testing"
)

func TestScopedAdapters(t *testing.T) {
	a := []string{"repair", "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222", "42", digest("state"), randomID(), "helm", "42", digest("source"), digest("render")}
	view := func() *LabChange { b, _ := json.Marshal(a); return LabAdapter(b) }
	for _, adapter := range []string{"helm", "compose", "terraform", "tofu", "ansible"} {
		a[6] = adapter
		if adapter != "helm" && adapter != "compose" {
			a[7] = "43"
			if view() != nil {
				t.Fatal("revision mismatch")
			}
			a[7] = "42"
		}
		plan := view()
		if plan == nil || plan.Adapter != adapter || plan.Before != 8081 || plan.After != 8080 || plan.Source != a[8] || plan.Render != a[9] {
			t.Fatal(plan)
		}
		for i := range a {
			v := a[i]
			a[i] = "bad"
			if view() != nil {
				t.Fatal(i)
			}
			a[i] = v
		}
		a[0] = "rollback"
		if view().Before != 8080 {
			t.Fatal("not inverse")
		}
		a[0] = "repair"
	}
	a = append(a, "--privileged")
	if view() != nil {
		t.Fatal("unexpected args")
	}
}
