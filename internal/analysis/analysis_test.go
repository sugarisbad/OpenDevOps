package analysis

import (
	"strings"
	"testing"
)

func TestReviewTracksNewLinesAcrossFiles(t *testing.T) {
	patch := `--- a/app.yaml
+++ b/app.yaml
@@ -7,3 +7,4 @@
-image: old:latest
 spec:
   replicas: 0
+  image: "app:latest"
+  imagePullPolicy: Never
@@ -21 +22 @@
-replicas: 2
+replicas: 0
--- a/README.md
+++ b/README.md
@@ -0,0 +1 @@
+image: doc:latest
--- /dev/null
+++ b/Dockerfile
@@ -0,0 +1 @@
+FROM --platform=linux/arm64 app:latest AS build
`
	got, err := Review(strings.ReplaceAll(patch, "\n", "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0].Line != 9 || got[1].ID != "K8S002" || got[2].Line != 22 || got[3].File != "Dockerfile" {
		t.Fatalf("unexpected findings: %+v", got)
	}
}

func TestRejectTruncatedPatch(t *testing.T) {
	if _, err := Review("+++ b/x.yml\n@@ -0,0 +1,2 @@\n+replicas: 2\n"); err == nil {
		t.Fatal("expected incomplete patch error")
	}
}

func TestDistinctResources(t *testing.T) {
	got := Diagnose("jobs   0/1 CrashLoopBackOff\njobs   0/1 CrashLoopBackOff\nweb   0/1 CrashLoopBackOff\n", true)
	if len(got) != 2 || got[0].Resource != "jobs" || got[1].Resource != "web" {
		t.Fatalf("%+v", got)
	}
}

func BenchmarkDiagnose(b *testing.B) {
	data := strings.Repeat("Normal  Pulled  Successfully pulled image\n", 1000) + "Warning  OOMKilled\n"
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		if len(Diagnose(data, false)) != 1 {
			b.Fatal("missed terminal symptom")
		}
	}
}
