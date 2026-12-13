package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func platformTestTarget(t *testing.T) source.PlatformSpec {
	return source.PlatformSpec{
		Kubeconfig: filepath.Join(t.TempDir(), "private kubeconfig"), Context: "lab", Namespace: "staging", Name: "checkout",
		Image: "registry.example.com/team/checkout@sha256:" + strings.Repeat("a", 64), Port: 8080, Replicas: 1,
	}
}

func TestPlatformOffline(t *testing.T) {
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	s := platformTestTarget(t)
	args := []string{"platform", "--kubeconfig", s.Kubeconfig, "--context", s.Context, "--namespace", s.Namespace,
		"--name", s.Name, "--image", s.Image, "--port", "8080", "--replicas", "1"}
	for _, invalid := range []string{
		"--kubeconfig relative", "--image registry.example.com/app:latest", "--port 0x50", "--replicas 101",
		"--max-replicas 1", "--host app.example.com", "--external-dns", "--storage-gib 1", "--db-secret password-private",
		"--snapshots missing", "--ask=question", "--yes", "extra",
	} {
		out, prompts := compatRun(t, append(args, strings.Fields("--run "+invalid)...), "yes\n", 2)
		if out != "" || strings.Contains(prompts, "Type yes") || strings.Contains(prompts, "password-private") {
			t.Fatal(invalid, out, prompts)
		}
	}
	args = append(args, strings.Fields("--max-replicas 5 --host app.example.com --ingress-class nginx --tls-secret cert --external-dns "+
		"--pull-secret reg-auth --object-secret bucket-auth --database postgres --db-secret db-auth "+
		"--storage-gib 8 --storage-class ssd --snapshot-class csi-backup --restore-from previous")...)
	text, prompts := compatRun(t, args, "", 0)
	for _, want := range []string{"Offline preview", s.Kubeconfig, `Context "lab"`, "namespace staging", "Deployment/checkout",
		s.Image, "8080", "HorizontalPodAutoscaler", "Ingress", "app.example.com", "nginx", "cert", "ExternalDNS",
		"reg-auth", "bucket-auth", "postgres", "StatefulSet/checkout-db", "db-auth", "PVC", "8 GiB", "ssd",
		"VolumeSnapshot/checkout-backup", "csi-backup", "previous", "Cost", "--run"} {
		if prompts != "" || !strings.Contains(text, want) {
			t.Fatalf("missing %q: %s %s", want, text, prompts)
		}
	}
	out, prompts := compatRun(t, append(args, "--json"), "", 0)
	var report platformReport
	if prompts != "" || strings.Contains(out, "private kubeconfig") || json.Unmarshal([]byte(out), &report) != nil ||
		report.Command != "platform" || report.Status != "preview" || report.Completed != 0 || !report.Spec.ExternalDNS ||
		report.Spec.RestoreFrom != "previous" || report.Spec.MaxReplicas != 5 || len(report.Objects) != 8 {
		t.Fatal(out, prompts)
	}
	report.Spec.Kubeconfig = s.Kubeconfig
	objects, err := report.Spec.Objects()
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(objects)
	if err != nil || !strings.Contains(out, string(want)) {
		t.Fatal("JSON omitted or altered the ordered manifests", err)
	}
	out, prompts = compatRun(t, append(args, "--json", "--run"), "no\n", 2)
	preview, _, offered := strings.Cut(prompts, "Type yes")
	if out != "" || !offered || !strings.Contains(preview, strings.Split(text, "Add --run")[0]) || strings.Contains(prompts, "Type approve") {
		t.Fatal(out, prompts)
	}
	if _, err := os.Stat(filepath.Dir(cfg)); !os.IsNotExist(err) {
		t.Fatal("preview or refusal created local state", err)
	}
}

func TestPlatformExactApproval(t *testing.T) {
	id := strings.Repeat("a", 64)
	o := platformOptions{spec: platformTestTarget(t), run: true, json: true}
	for _, tc := range []struct {
		answer   string
		approved bool
	}{
		{"yes\n", false},
		{"approve " + strings.Repeat("b", 64) + "\n", false},
		{" approve " + id + "\n", false},
		{"approve " + id, false},
		{"approve " + id + "\r\n", true},
	} {
		var out, prompts strings.Builder
		c := chat{reader: bufio.NewReader(strings.NewReader("yes\n" + tc.answer)), out: &out, prompts: &prompts}
		err := o.execute(t.Context(), &c, func(ctx context.Context, s source.PlatformSpec, confirm func(context.Context, string) string, progress func(string)) (change.PlatformResult, error) {
			if s != o.spec {
				t.Fatal("different live target")
			}
			progress("preflight complete")
			got := confirm(ctx, id)
			if got == "" {
				return change.PlatformResult{Status: "declined", PlanID: id}, errors.New("declined")
			}
			if got != id {
				t.Fatal("approval for another plan")
			}
			return change.PlatformResult{Status: "verified", PlanID: id, Completed: 2}, nil
		})
		var r platformReport
		if (err == nil) != tc.approved || json.Unmarshal([]byte(out.String()), &r) != nil ||
			r.PlanID != id || (r.Status == "verified" && r.Completed == 2) != tc.approved ||
			!strings.Contains(prompts.String(), "preflight complete\nType approve "+id) {
			t.Fatal(tc, err, out.String(), prompts.String())
		}
	}
}

func TestChatPlatformLocalFields(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	s := platformTestTarget(t)
	answers := []string{s.Kubeconfig, s.Context, s.Namespace, s.Name, s.Image, "8080", "1", "5", "app.example.com",
		"nginx", "cert", "да", "reg-auth", "bucket-auth", "mysql", "db-auth", "8", "ssd", "csi-backup", "previous", "no", ""}
	for _, request := range []string{"Разверни приложение", "Deploy an application in production with 20 replicas", "/do platform"} {
		var out, prompts strings.Builder
		c := chat{reader: bufio.NewReader(strings.NewReader(strings.Join(answers, "\n"))), out: &out, prompts: &prompts}
		c.complete = func(context.Context, string, string) (*advisor.Advice, error) {
			t.Fatal("sent local workflow to model")
			return nil, nil
		}
		err := c.turn(t.Context(), request)
		preview, _, offered := strings.Cut(prompts.String(), "Type yes")
		if err == nil || out.Len() != 0 || !offered || strings.Contains(preview, "production") || strings.Contains(prompts.String(), "Type approve") {
			t.Fatal(request, err, out.String(), prompts.String())
		}
		for _, want := range []string{"Имя приложения", `Context "lab"`, "namespace staging", "replicas: 1", "Deployment/checkout",
			"app.example.com", "ExternalDNS", "Database: mysql", "csi-backup", "previous", "Введите yes"} {
			if !strings.Contains(preview, want) {
				t.Fatalf("missing %q: %s", want, preview)
			}
		}
	}
	for _, flag := range []string{"--snapshots", "--cloud-snapshots", "--linux-snapshots"} {
		_, prompt := compatRun(t, []string{"chat", "--provider", "offline", flag, "missing", "/do platform"}, "yes\n", 2)
		if !strings.Contains(prompt, "changes are disabled") || strings.Contains(prompt, "kubeconfig") {
			t.Fatal(prompt)
		}
	}
}
