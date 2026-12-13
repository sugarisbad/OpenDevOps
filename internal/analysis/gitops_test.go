package analysis

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestGitOpsFixtures(t *testing.T) {
	const applied = "284bbec6d4f8470c9afbfb0981e045d2cb8c89f1"
	for _, tc := range []struct {
		file, kind, resource, sync, health, revision string
		healthy                                      bool
	}{
		{"argocd-healthy", "argocd", "Application", "Synced", "Healthy", applied, true},
		{"argocd-drift", "argocd", "Application", "OutOfSync", "Degraded", "7ef7a32a023ba2e1cdce8f8eaea61504b30ec4ff", false},
		{"flux-healthy", "flux", "Kustomization", "Ready", "Healthy", "main@sha1:" + applied, true},
		{"flux-drift", "flux", "Kustomization", "NotReady", "Degraded", "main@sha1:" + applied, false},
	} {
		t.Run(tc.file, func(t *testing.T) {
			raw, err := os.ReadFile("../../examples/gitops/" + tc.file + ".json")
			if err != nil {
				t.Fatal(err)
			}
			got, err := GitOps(string(raw), tc.kind, "staging", "checkout")
			want := GitOpsSummary{tc.resource, "staging", "checkout", tc.sync, tc.health, tc.revision, tc.healthy}
			if err != nil || *got != want {
				t.Fatalf("got %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

const argoTarget = `{"apiVersion":"argoproj.io/v1alpha1","kind":"Application",
	"metadata":{"name":"checkout","namespace":"staging"},
	"status":{"sync":{"status":"Synced"},"health":{"status":"Healthy"}}}`

func TestArgoRequiresSyncAndHealth(t *testing.T) {
	for _, tc := range []struct{ from, to, sync, health string }{
		{"Synced", "OutOfSync", "OutOfSync", "Healthy"},
		{"Healthy", "Progressing", "Synced", "Progressing"},
		{"Healthy", "Suspended", "Synced", "Suspended"},
		{"Healthy", "Missing", "Synced", "Missing"},
		{"Healthy", "Unknown", "Synced", "Unknown"},
		{"Synced", "synced", "Unknown", "Healthy"},
		{`"sync"`, `"unused"`, "Missing", "Healthy"},
		{`"status":{`, `"unused":{`, "Missing", "Missing"},
		{`"name"`, `"deletionTimestamp":"2026-01-01T00:00:00Z","name"`, "Synced", "Terminating"},
	} {
		raw := strings.Replace(argoTarget, tc.from, tc.to, 1)
		got, err := GitOps(raw, "argocd", "staging", "checkout")
		if err != nil || got.Healthy || got.Sync != tc.sync || got.Health != tc.health {
			t.Errorf("%s -> %s: %+v, %v", tc.from, tc.to, got, err)
		}
	}
}

func TestFluxHelmReleaseReadiness(t *testing.T) {
	const release = `{"apiVersion":"helm.toolkit.fluxcd.io/v2","kind":"HelmRelease",
		"metadata":{"name":"checkout","namespace":"staging","generation":7},
		"spec":{"suspend":false},
		"status":{"lastAttemptedRevision":"1.2.3-rc.1","observedGeneration":7,
		"conditions":[{"type":"Ready","status":"True","observedGeneration":7}]}}`
	for _, tc := range []struct{ name, from, to, sync string }{
		{"current", `"generation":7`, `"generation":7`, "Ready"},
		{"stale status", `"observedGeneration":7,`, `"observedGeneration":6,`, "Stale"},
		{"stale condition", `"observedGeneration":7}`, `"observedGeneration":6}`, "Stale"},
		{"condition only", `"observedGeneration":7,`, "", "Ready"},
		{"status only", `,"observedGeneration":7}`, `}`, "Ready"},
		{"no observation", `"observedGeneration"`, `"unused"`, "Unknown"},
		{"no generation", `"generation"`, `"unused"`, "Unknown"},
		{"suspended", `"suspend":false`, `"suspend":true`, "Suspended"},
		{"not ready", "True", "False", "NotReady"},
		{"unknown", "True", "Unknown", "Unknown"},
		{"no ready", "Ready", "Released", "Missing"},
		{"conflicting", `]`, `,{"type":"Ready","status":"False"}]`, "Unknown"},
		{"reconciling", `]`, `,{"type":"Reconciling","status":"True"}]`, "Reconciling"},
		{"stalled", `]`, `,{"type":"Stalled","status":"True"}]`, "Stalled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.ReplaceAll(release, tc.from, tc.to)
			got, err := GitOps(raw, "helmrelease", "staging", "checkout")
			if err != nil || got.Kind != "HelmRelease" || got.Sync != tc.sync || got.Healthy != (tc.sync == "Ready") || got.Revision != "1.2.3-rc.1" {
				t.Fatalf("got %+v, %v; want %s", got, err, tc.sync)
			}
		})
	}
}

func TestGitOpsSelection(t *testing.T) {
	list := func(objects ...string) string {
		return `{"apiVersion":"v1","kind":"List","items":[` + strings.Join(objects, ",") + `]}`
	}
	otherNamespace := strings.Replace(argoTarget, "staging", "prod", 1)
	otherName := strings.Replace(argoTarget, "checkout", "checkout-v2", 1)
	wrongGroup := strings.Replace(argoTarget, "argoproj.io", "argoproj.io.invalid", 1)
	wrongKind := strings.Replace(argoTarget, "Application", "ApplicationSet", 1)
	got, err := GitOps(list(otherNamespace, argoTarget, otherName), "argocd", "staging", "checkout")
	if err != nil || !got.Healthy || got.Name != "checkout" || got.Namespace != "staging" {
		t.Fatalf("%+v, %v", got, err)
	}
	for _, raw := range []string{
		`{`, `null`, `[]`, `{}`, argoTarget + argoTarget, `{"kind":"List","apiVersion":"v1","items":{}}`,
		list(), list(otherName, otherNamespace), list(argoTarget, argoTarget), list(wrongGroup, wrongKind),
		otherName, otherNamespace, wrongGroup, wrongKind,
		strings.Replace(argoTarget, `"Healthy"`, `true`, 1),
		strings.Replace(argoTarget, "argoproj.io/v1alpha1", "argoproj.io/", 1),
	} {
		if got, err := GitOps(raw, "argocd", "staging", "checkout"); err == nil || got != nil {
			t.Errorf("accepted invalid or ambiguous snapshot: %s", raw)
		}
	}
	for _, selector := range [][3]string{{"other", "staging", "checkout"}, {"flux", "staging", "checkout"}, {"argocd", "", "checkout"}, {"argocd", "staging", ""}} {
		if _, err := GitOps(argoTarget, selector[0], selector[1], selector[2]); err == nil {
			t.Errorf("accepted selector %q", selector)
		}
	}
}

func TestGitOpsExcludesSensitiveData(t *testing.T) {
	const raw = `{"apiVersion":"argoproj.io/v1alpha1","kind":"Application",
		"metadata":{"name":"checkout","namespace":"staging","annotations":{"note":"private"}},
		"spec":{"source":{"repoURL":"private","targetRevision":"private"}},
		"status":{"sync":{"status":"private","revision":"https://private@example.com"},
		"health":{"status":"private","message":"private"},
		"conditions":[{"type":"ComparisonError","message":"private"}]}}`
	got, err := GitOps(raw, "argocd", "staging", "checkout")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got)
	if err != nil || string(data) != `{"kind":"Application","namespace":"staging","name":"checkout","sync":"Unknown","health":"Unknown","revision":"","healthy":false}` {
		t.Fatalf("unexpected report: %s, %v", data, err)
	}
	_, err = GitOps(strings.Replace(raw, `"sync"`, `"sync":"private","unused"`, 1), "argocd", "staging", "checkout")
	if err == nil || strings.Contains(err.Error(), "private") {
		t.Fatalf("unexpected parse error: %v", err)
	}
}
