package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestObserveOffline(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	path := filepath.Join(t.TempDir(), "private kubeconfig")
	args := []string{"observe", "--kubeconfig", path, "--context", "lab", "--namespace", "metrics", "--name", "demo", "--admin-secret", "admin-ref"}
	for _, invalid := range []string{
		"--kubeconfig relative", "--namespace kube-system", "--admin-secret=", "--slack-secret https://private.example/hook",
		"--slack-secret admin-ref", "--telegram-secret tg", "--telegram-chat-id -100", "--telegram-chat-id 0",
		"--telegram-secret tg --telegram-chat-id 0x10", "--telegram-secret tg --telegram-chat-id 4503599627370496",
		"--snapshots missing", "--ask=question", "--yes", "extra",
	} {
		out, prompts := compatRun(t, append(args, strings.Fields("--run "+invalid)...), "yes\n", 2)
		if out != "" || strings.Contains(prompts, "Type yes") || strings.Contains(prompts, "private.example") {
			t.Fatal(invalid, out, prompts)
		}
	}
	text, prompts := compatRun(t, args, "", 0)
	if prompts != "" || !strings.Contains(text, "External notifications are disabled") {
		t.Fatal(text, prompts)
	}
	args = append(args, "--slack-secret", "slack-ref", "--telegram-secret", "telegram-ref", "--telegram-chat-id", "-1001234567890")
	text, prompts = compatRun(t, args, "", 0)
	for _, want := range []string{"Offline preview", path, `Context "lab"`, "namespace metrics", "ConfigMap/demo-config",
		"4 internal ClusterIP Services", "4 single-replica Deployments", "Deployment/demo-prometheus", "Deployment/demo-loki",
		"Deployment/demo-alertmanager", "Deployment/demo-grafana", "@sha256:", "ephemeral", "admin-ref", "slack-ref",
		"telegram-ref", "-1001234567890", "external notifications", "Cost:", "--run"} {
		if prompts != "" || !strings.Contains(text, want) {
			t.Fatalf("missing %q: %s %s", want, text, prompts)
		}
	}
	out, prompts := compatRun(t, append(args, "--json"), "", 0)
	var r observeReport
	if prompts != "" || strings.Contains(out, "private kubeconfig") || json.Unmarshal([]byte(out), &r) != nil ||
		r.Command != "observe" || r.Status != "preview" || !strings.Contains(out, `"completed":0`) || strings.Contains(out, `"plan_id"`) ||
		r.Spec.TelegramChatID != -1001234567890 || r.Spec.SlackSecret != "slack-ref" || len(r.Objects) != 9 {
		t.Fatal(out, prompts)
	}
	r.Spec.Kubeconfig = path
	objects, err := r.Spec.Objects()
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(objects)
	if err != nil || !strings.Contains(out, string(want)) {
		t.Fatal("JSON omitted or altered the ordered manifests", err)
	}
	out, prompts = compatRun(t, append(args, "--run", "--json"), "no\n", 2)
	preview, _, offered := strings.Cut(prompts, "Type yes")
	if out != "" || !offered || !strings.Contains(preview, strings.Split(text, "Add --run")[0]) || strings.Contains(prompts, "Type approve") {
		t.Fatal(out, prompts)
	}
}

func TestObserveExactApproval(t *testing.T) {
	id := strings.Repeat("a", 64)
	o := observeOptions{run: true, json: true, spec: source.ObserveSpec{
		Kubeconfig: t.TempDir(), Context: "lab", Namespace: "metrics", Name: "demo", AdminSecret: "admin-ref",
	}}
	for _, answer := range []string{"yes\n", "approve " + strings.Repeat("b", 64) + "\n", " approve " + id + "\n", "approve " + id, "approve " + id + "\r\n"} {
		var out, prompts strings.Builder
		c := chat{reader: bufio.NewReader(strings.NewReader("yes\n" + answer)), out: &out, prompts: &prompts}
		err := o.execute(t.Context(), &c, func(ctx context.Context, s source.ObserveSpec, confirm func(context.Context, string) string, progress func(string)) (change.PlatformResult, error) {
			if s != o.spec {
				t.Fatal("different live target")
			}
			progress("preflight complete")
			if confirm(ctx, id) != id {
				return change.PlatformResult{Status: "declined", PlanID: id}, errors.New("declined")
			}
			return change.PlatformResult{Status: "verified", PlanID: id, Completed: 9}, nil
		})
		var r observeReport
		approved := answer == "approve "+id+"\r\n"
		if (err == nil) != approved || json.Unmarshal([]byte(out.String()), &r) != nil || r.PlanID != id ||
			(r.Status == "verified" && r.Completed == 9) != approved || !strings.Contains(prompts.String(), "preflight complete\nType approve "+id) {
			t.Fatal(answer, err, out.String(), prompts.String())
		}
	}
}
