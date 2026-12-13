package analysis

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

func TestEvaluation(t *testing.T) {
	raw, err := os.ReadFile("../../evaluations/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Input, Adapter, File, Compare string
		Patch                               bool
		Rollout                             bool
		Namespace                           string
		Provider                            string
		Want                                []string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("empty evaluation set")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var findings []Finding
			if c.Adapter == "ci" {
				raw := c.Input
				if c.File != "" {
					data, err := os.ReadFile("../../examples/" + c.File)
					if err != nil {
						t.Fatal(err)
					}
					raw = string(data)
				}
				s, err := CI(raw)
				if err != nil {
					t.Fatal(err)
				}
				findings = s.Findings()
			} else if c.Adapter != "" {
				load := func(path string) string {
					t.Helper()
					data, err := os.ReadFile("../../examples/" + path)
					if err != nil {
						t.Fatal(err)
					}
					return string(data)
				}
				var infra Infrastructure
				var err error
				switch c.Adapter {
				case "linux":
					for _, kind := range []string{"service", "disk", "pressure"} {
						check, err := ParseLinux(kind, load(c.File+"/"+kind+".txt"))
						if err != nil {
							t.Fatal(err)
						}
						findings = append(findings, check.Findings()...)
					}
				case "cloud":
					var inventory Inventory
					inventory, err = ParseInventory(c.Provider, load(c.File+"/"+c.Provider+".json"))
					findings = inventory.Findings()
				case "telemetry":
					var cluster Cluster
					if c.Rollout {
						for _, kind := range []string{"pods", "events", "releases"} {
							if err := cluster.Add(kind, load(c.File+"/"+kind+".json")); err != nil {
								t.Fatal(err)
							}
						}
					}
					end := time.Date(2026, 1, 15, 12, 15, 0, 0, time.UTC)
					var summaries []Telemetry
					for _, kind := range []string{"prometheus", "loki", "grafana"} {
						s, err := ParseTelemetry(kind, load(c.File+"/"+kind+".json"), c.Namespace, end.Add(-15*time.Minute), end, 50)
						if err != nil {
							t.Fatal(err)
						}
						summaries = append(summaries, s)
					}
					evidence, deployment := cluster.Correlate(c.Namespace)
					findings = append(deployment, CorrelateTelemetry(evidence, summaries)...)
				case "compare":
					infra.Comparison, err = ComparePlans(load(c.File), load(c.Compare))
				case "ansible":
					infra.Ansible, err = Ansible(load(c.File))
				case "argocd", "flux", "helmrelease":
					var g *GitOpsSummary
					g, err = GitOps(load(c.File), c.Adapter, "staging", "checkout")
					infra.GitOps = []*GitOpsSummary{g}
				default:
					t.Fatalf("unknown adapter %s", c.Adapter)
				}
				if err != nil {
					t.Fatal(err)
				}
				findings = append(findings, infra.Findings()...)
			} else if c.Patch {
				var err error
				findings, err = Review(c.Input)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				findings = Diagnose(c.Input, false)
			}
			var got []string
			for _, f := range findings {
				got = append(got, f.ID)
			}
			if !slices.Equal(got, c.Want) {
				t.Fatalf("got %v; want %v", got, c.Want)
			}
		})
	}
}
