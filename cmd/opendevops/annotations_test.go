package main

import (
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

func TestAnnotationsReviewLocations(t *testing.T) {
	findings, err := analysis.Review(`+++ b/.github/workflows/build job.yml
@@ -7,2 +7,2 @@
 jobs:
-  continue-on-error: false
+  continue-on-error: true
+++ b/deploy/Dockerfile
@@ -0,0 +1 @@
+FROM app:latest
`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := writeAnnotations(&out, findings); err != nil {
		t.Fatal(err)
	}
	want := "::warning file=.github/workflows/build job.yml,line=8,title=CI001 CI step ignores failures::Verify that this step is optional; required checks should propagate failures.\n" +
		"::warning file=deploy/Dockerfile,line=1,title=IMG001 Mutable %3Alatest image tag::Pin the image by digest so rollbacks use the same artifact.\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}

func TestAnnotationEscaping(t *testing.T) {
	f := analysis.Finding{
		File: `.\deploy\app%0A:v2,line=1.yaml`, Line: 42,
		ID: "ID,1", Issue: "100%:\r\n::error::oops",
		Action: "Check: a, b%25\r\n::endgroup::",
	}
	var out strings.Builder
	if err := writeAnnotations(&out, []analysis.Finding{f}); err != nil {
		t.Fatal(err)
	}
	want := "::warning file=deploy/app%250A%3Av2%2Cline=1.yaml,line=42,title=ID%2C1 100%25%3A%0D%0A%3A%3Aerror%3A%3Aoops::Check: a, b%2525%0D%0A::endgroup::\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}

func TestAnnotationUnsafePaths(t *testing.T) {
	for _, file := range []string{
		"", ".", "/abs.yml", "../app.yml", `dir\..\app.yml`, `C:\app.yml`, "C:app.yml",
		`\\server\app.yml`, "app\r\n::error::x.yml", "app\x00.yml",
	} {
		var out strings.Builder
		f := analysis.Finding{File: file, Line: 8, ID: "ID", Issue: "Issue", Action: "Fix"}
		if err := writeAnnotations(&out, []analysis.Finding{f}); err != nil {
			t.Fatal(err)
		}
		if out.String() != "::warning title=ID Issue::Fix\n" {
			t.Errorf("path %q: got %q", file, out.String())
		}
	}
}

func TestAnnotationsEmpty(t *testing.T) {
	var out strings.Builder
	if err := writeAnnotations(&out, nil); err != nil || out.Len() != 0 {
		t.Fatalf("unexpected output %q, error %v", out.String(), err)
	}
}
