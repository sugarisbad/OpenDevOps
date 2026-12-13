package analysis

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestCIExamples(t *testing.T) {
	for file, want := range map[string]CISummary{
		"healthy.json": {Total: 2, Passed: 2, Problems: []CIJob{}},
		"failed.json": {
			Total: 4, Passed: 1, Failed: 2, Cancelled: 1,
			Problems: []CIJob{
				{Name: "Unit tests", Conclusion: "failure", Steps: []string{"Run unit tests"}},
				{Name: "Integration tests", Conclusion: "timed_out", Steps: []string{"Wait for readiness"}},
				{Name: "Browser tests", Conclusion: "cancelled", Steps: []string{}},
			},
		},
	} {
		raw, err := os.ReadFile("../../examples/ci/" + file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := CI(string(raw))
		if err != nil || !reflect.DeepEqual(got, &want) {
			t.Errorf("%s: got %+v, %v; want %+v", file, got, err, want)
		}
	}
}

func TestCIIncompleteAndSkipped(t *testing.T) {
	got, err := CI(` [
		{"name":"checks","status":"queued","conclusion":null},
		{"name":"checks","status":"in_progress","conclusion":"success"},
		{"name":"checks","status":"completed","conclusion":""},
		{"name":"checks","conclusion":"action_required"},
		{"name":"checks","conclusion":"stale"},
		{"name":"checks","conclusion":"private-value"},
		{"name":"checks","conclusion":"neutral"},
		{"name":"checks","conclusion":"skipped"},
		{"name":"checks","conclusion":"success"}
	]`)
	if err != nil || got.Total != 9 || got.Pending != 6 || got.Skipped != 2 || got.Passed != 1 || len(got.Problems) != 6 {
		t.Fatalf("unexpected summary: %+v, %v", got, err)
	}
	for _, job := range got.Problems {
		if job.Conclusion != "pending" {
			t.Fatalf("unexpected problem: %+v", job)
		}
	}
	if findings := got.Findings(); len(findings) != 1 || findings[0].ID != "CI004" {
		t.Fatalf("unexpected findings: %+v", findings)
	}
	if findings := (CISummary{Total: 2, Passed: 1, Skipped: 1}).Findings(); len(findings) != 0 {
		t.Fatalf("unexpected findings: %+v", findings)
	}
}

func TestCIFindingsAndFailedSteps(t *testing.T) {
	got, err := CI(`{"jobs":[
		{"name":"local-build","conclusion":"failure","steps":[
			{"name":"local-test","conclusion":"failure"},
			{"name":"local-cleanup","conclusion":"failure"}]},
		{"name":"local-build","conclusion":"failure"},
		{"name":"local-package","conclusion":"cancelled","steps":[{"name":"ignore","conclusion":"failure"}]},
		{"name":"local-release","conclusion":"cancelled"},
		{"name":"local-deploy","status":"waiting"}
	]}`)
	if err != nil || len(got.Problems) != 5 || got.Failed != 2 || got.Cancelled != 2 ||
		!reflect.DeepEqual(got.Problems[0].Steps, []string{"local-test", "local-cleanup"}) || len(got.Problems[2].Steps) != 0 {
		t.Fatalf("unexpected summary: %+v, %v", got, err)
	}
	findings := got.Findings()
	if len(findings) != 3 {
		t.Fatalf("expected one finding per status: %+v", findings)
	}
	for i, id := range []string{"CI002", "CI003", "CI004"} {
		f := findings[i]
		if f.ID != id || f.Issue == "" || f.Action == "" || strings.Contains(f.Issue+f.Action, "local-") || f.Resource != "" || f.File != "" {
			t.Errorf("unexpected finding: %+v", f)
		}
	}
}

func TestCIPrivacyAndConsoleLabels(t *testing.T) {
	got, err := CI(`{"message":"private","jobs":[
		{"name":"Build\n\u001b` + strings.Repeat("界", 200) + `","conclusion":"failure",
		 "logs":"private","credentials":{"value":"private"},"steps":[
			{"name":"Run tests\u202e","message":"private","log":"private","conclusion":"failure"},
			{"name":"Run deploy --password private","conclusion":"failure"},
			{"name":"Run ghp_private","conclusion":"failure"},
			{"name":"Clone https://user:private@example.test","conclusion":"failure"}]},
		{"name":"TOKEN=private","conclusion":"cancelled"}
	]}`)
	if err != nil || len(got.Problems) != 2 {
		t.Fatalf("unexpected summary: %+v, %v", got, err)
	}
	data, err := json.Marshal(got)
	if err != nil || strings.Contains(string(data), "private") {
		t.Fatalf("unexpected report: %s, %v", data, err)
	}
	job := got.Problems[0]
	if !strings.HasPrefix(job.Name, "Build") || len([]rune(job.Name)) > 120 || strings.ContainsAny(job.Name, "\n\x1b�") ||
		!reflect.DeepEqual(job.Steps, []string{"Run tests", "[redacted]", "[redacted]", "[redacted]"}) {
		t.Fatalf("unsafe labels: %+v", job)
	}
}

func TestCIRejectsInvalidOrPartialReports(t *testing.T) {
	for _, raw := range []string{
		`private-input`, `{}`, `null`, `[]`, `{"jobs":[]}`, `{"jobs":null}`, `{"jobs":{}}`, `[null]`, `[{}]`,
		`[{"name":"private","steps":"private"}]`, `[{"name":"private","conclusion":false}]`,
		`{"total_count":2,"jobs":[{"name":"private","conclusion":"success"}]}`,
		`{"total_count":0,"jobs":[{"name":"private","conclusion":"success"}]}`,
	} {
		if got, err := CI(raw); err == nil || got != nil || strings.Contains(err.Error(), "private") {
			t.Errorf("expected a safe error for %q, got %+v, %v", raw, got, err)
		}
	}
}
