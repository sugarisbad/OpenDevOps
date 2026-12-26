package source

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestChartSuppression(t *testing.T) {
	raw := "kind: Secret\nmetadata: {name: CANARY}\n---\nkind: ConfigMap\n---\nkind: Service\nmetadata: {name: demo}\n"
	objects, n, e := chartResources([]byte(raw))
	if e != nil || len(objects) != 1 || n != 2 {
		t.Fatal(n, e)
	}
	if _, _, err := chartResources([]byte(raw + "---\n" + raw)); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, _, err := renderChart(t.Context(), "", map[string]string{"Chart.yaml": "demo", "../escape": "demo"}); err == nil {
		t.Fatal("unexpected success")
	}
	for _, name := range []string{"../escape", "templates/../../x.yaml", "templates/plugin.sh", "charts/sub.tgz", "/Chart.yaml"} {
		if chartFile.MatchString(name) {
			t.Fatal("unsafe path", name)
		}
	}
}
func TestLocalChartPair(t *testing.T) {
	if os.Getenv("OPENDEVOPS_TEST_HELM") != "1" {
		t.Skip("requires local Helm")
	}
	var input ChartPair
	b, err := os.ReadFile("../../examples/cloud/chart-check.json")
	if err != nil || json.Unmarshal(b, &input) != nil {
		t.Fatal("bad chart fixture")
	}
	r, err := ReviewCharts(t.Context(), input)
	if err != nil || r.Changed != 1 || r.Suppressed != 2 || r.Linted != 2 || r.Rendered != 2 {
		t.Fatal(r, err)
	}
	input.After["templates/service.yaml"] = "{{ fail \"SECRET_CANARY\" }}"
	if _, err := ReviewCharts(t.Context(), input); err == nil || strings.Contains(err.Error(), "CANARY") {
		t.Fatal("template error escaped")
	}
}
