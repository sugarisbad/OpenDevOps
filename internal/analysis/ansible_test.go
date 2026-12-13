package analysis

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestAnsibleExamples(t *testing.T) {
	for file, want := range map[string]AnsibleSummary{
		"healthy.json": {Tasks: 2, Issues: []AnsibleTask{}},
		"failed.json": {
			Tasks: 3, Changed: 1, Failed: 1, Unreachable: 1,
			Issues: []AnsibleTask{
				{Name: "Gather facts", Unreachable: 1},
				{Name: "Update application configuration", Changed: 2},
				{Name: "Check application service", Failed: 1},
			},
		},
	} {
		raw, err := os.ReadFile("../../examples/ansible/" + file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Ansible(string(raw))
		if err != nil || !reflect.DeepEqual(got, &want) {
			t.Errorf("%s: got %+v, %v; want %+v", file, got, err, want)
		}
	}
}

func TestAnsibleOverlappingStatusesAndRepeatedNames(t *testing.T) {
	got, err := Ansible(`{"plays":[
		{"tasks":[
			{"task":{"name":"Skip this"},"hosts":{"one":{"skipped":true}}},
			{"task":{"name":"Configure"},"hosts":{
				"one":{"changed":true,"failed":true,"results":[{"changed":true},{"failed":true}]},
				"two":{"failed":true},
				"three":{"unreachable":true},
				"four":{"unreachable":true}
			}}
		]},
		{"tasks":[{"task":{"name":"Configure"},"hosts":{"five":{"changed":true}}}]}
	]}`)
	want := &AnsibleSummary{
		Tasks: 3, Changed: 2, Failed: 1, Unreachable: 1,
		Issues: []AnsibleTask{
			{Name: "Configure", Changed: 1, Failed: 2, Unreachable: 2},
			{Name: "Configure", Changed: 1},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestAnsiblePrivacy(t *testing.T) {
	got, err := Ansible(`{"plays":[{"play":{"name":"private-play","vars":{"token":"private-value"}},"tasks":[
		{"task":{"name":"Check file"},"hosts":{"private-host":{
			"failed":true,"msg":"private-message","invocation":{"module_args":{"path":"private-path"}},
			"results":[{"stdout":"private-stdout"}]
		}}},
		{"task":{"name":"private-task","no_log":true},"hosts":{"one":{"changed":true}}},
		{"task":{"name":"private-task"},"hosts":{"one":{"changed":true},"two":{"_ansible_no_log":true}}},
		{"task":{"name":"private-task"},"hosts":{"one":{"no_log":true,"failed":true}}},
		{"task":{"name":"private-task"},"hosts":{"one":{"censored":"private-message","unreachable":true}}},
		{"task":{"name":"Set {{ private_var }}"},"hosts":{"one":{"changed":true}}},
		{"task":{"name":"Configure private-host."},"hosts":{"private-host":{"changed":true}}},
		{"task":{"name":"private-loop"},"hosts":{"one":{"changed":true,"results":[{"censored":"private-item"}]}}}
	]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private") || len(got.Issues) != 8 || got.Issues[0].Name != "Check file" ||
		got.Changed != 5 || got.Failed != 2 || got.Unreachable != 1 {
		t.Fatalf("unexpected report: %s", data)
	}
}

func TestAnsibleBoundedName(t *testing.T) {
	got, err := Ansible(`{"plays":[{"tasks":[{"task":{"name":"Apply\n\u001b` +
		strings.Repeat("界", 200) + `"},"hosts":{"one":{"changed":true}}}]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	name := got.Issues[0].Name
	if !strings.HasPrefix(name, "Apply") || strings.ContainsAny(name, "\n\x1b�") || len([]rune(name)) > 120 {
		t.Fatalf("unsafe display name: %q", name)
	}
}

func TestAnsibleRejectsInvalidReports(t *testing.T) {
	for _, raw := range []string{
		`private-input`,
		`{"stats":{"private-host":{"failures":1}}}`,
		`{"plays":[]}`,
		`{"plays":[{}]}`,
		`{"plays":[{"tasks":{}}]}`,
		`{"plays":[{"tasks":[{"hosts":{"one":{"changed":true}}}]}]}`,
		`{"plays":[{"tasks":[{"task":{"name":"private-task"}}]}]}`,
		`{"plays":[{"tasks":[{"task":{"name":"Test"},"hosts":[]}]}]}`,
		`{"plays":[{"tasks":[{"task":{"name":"Test"},"hosts":{"private-host":null}}]}]}`,
		`{"plays":[{"tasks":[{"task":{"name":"Test"},"hosts":{"one":{"failed":null}}}]}]}`,
		`{"plays":[{"tasks":[{"task":{"name":"Test"},"hosts":{"one":{"changed":"private-value"}}}]}]}`,
		`{"plays":[{"tasks":[{"task":{"name":"Test"},"hosts":{"one":{"failed":true}}},null]}]}`,
	} {
		if got, err := Ansible(raw); got != nil || err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("expected a safe error for %q, got %+v, %v", raw, got, err)
		}
	}
}
