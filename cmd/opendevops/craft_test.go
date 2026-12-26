package main

import (
	"bytes"
	"gopkg.in/yaml.v3"
	"strings"
	"testing"
)

func TestCIExports(t *testing.T) {
	for _, name := range []string{"sourcecraft", "gitverse"} {
		var b bytes.Buffer
		if run(t.Context(), []string{"ru", name}, strings.NewReader(""), &b, &b) != 0 {
			t.Fatal(name)
		}
		var doc map[string]any
		if yaml.Unmarshal(b.Bytes(), &doc) != nil || doc["on"] == nil || !strings.Contains(b.String(), "--fail-on-finding") {
			t.Fatal(name, b.String())
		}
		if name == "sourcecraft" && doc["workflows"] == nil || name == "gitverse" && doc["jobs"] == nil {
			t.Fatal("format")
		}
	}
	var b bytes.Buffer
	if run(t.Context(), []string{"ru", "sourcecraft-status", "--snapshot", "build"}, strings.NewReader(`{"id":"1","slug":"build","status":"CANARY"}`), &b, &b) != 1 || strings.Contains(b.String(), "CANARY") {
		t.Fatal(b.String())
	}
}
