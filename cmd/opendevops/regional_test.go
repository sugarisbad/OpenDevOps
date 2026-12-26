package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRegionalCLI(t *testing.T) {
	fixture, e := os.ReadFile("../../examples/cloud/ru-release.json")
	if e != nil {
		t.Fatal(e)
	}
	check := func(args, input string, exit int, wants ...string) {
		t.Helper()
		var out, err bytes.Buffer
		code := run(t.Context(), strings.Fields("ru "+args), strings.NewReader(input), &out, &err)
		result := out.String() + err.String()
		if code != exit || strings.Contains(result, "confidential") || strings.Contains(result, "registry.example") {
			t.Fatalf("exit %d %s", code, result)
		}
		for _, v := range wants {
			if !strings.Contains(result, v) {
				t.Errorf("missing %s in %s", v, result)
			}
		}
	}
	snap := "inspect --snapshot - --json --fail-on-finding"
	check("inspect --snapshot ../../examples/cloud/ru-selectel.json --fail-on-finding", "", 0, "selectel.cluster: ok", "pods.image: ok", "gitflic.pipeline: ok")
	check(snap, string(fixture), 1, "image_pull_failed", "unverified", "failed")
	check(snap, strings.ReplaceAll(string(fixture), "RUNNING", "confidential"), 1, "unknown")
	check(snap, strings.ReplaceAll(string(fixture), "HEALTHY", "UNHEALTHY"), 1, "unhealthy")
	check(snap, "{}", 2, "invalid")
	check(snap+" --run", "yes", 2, "cannot")
	live := "inspect --project 42 --sha " + strings.Repeat("a", 40)
	check(live, "", 0, "planned")
	check(live+" --run", "no\n", 2, "declined")
	check("inspect --project 1 --sha confidential", "", 2, "invalid")
	check("capabilities --json", "", 0, "gitflic", "export", "offline")
	check("gitverse", "", 0, "on: [push]", "opendevops review", "--fail-on-finding")
}
