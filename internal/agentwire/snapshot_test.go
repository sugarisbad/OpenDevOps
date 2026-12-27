package agentwire

import "testing"

func TestSnapshotRefusal(t *testing.T) {
	for k, s := range map[string]string{"helm": "[]", "deployment": `{"kind":"Deployment","apiVersion":"apps/v1","metadata":{"uid":"1","name":"a","namespace":"b","resourceVersion":"3","generation":2},"spec":{"replicas":1},"status":{"observedGeneration":1}}`, "compose": `[{"State":"running","Project":"p","Service":"a","State":"exited"}]`, "systemd": `[{}]`, "ci": "null", "../exec": "{}"} {
		if _, e := ParseSnapshot(k, []byte(s)); e == nil {
			t.Error(k)
		}
	}
	if ValidSummary("helm", "releases=2 deployed=2 failed=0 other=token") || ValidInput("exec", "abc") {
		t.Fatal("untyped report")
	}
}
