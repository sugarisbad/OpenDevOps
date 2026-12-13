package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const managedProvision = "provision --mode managed --name lab --zone ru-central1-a --workers 2 --admin-cidr 203.0.113.10/32 --version 1.34"
const provisionScope = " --profile dev --folder b1g0123456789abcdef0"

func TestProvisionOffline(t *testing.T) {
	cfg := isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	args := strings.Fields(managedProvision + provisionScope)
	text, prompts := compatRun(t, args, "", 0)
	for _, field := range []string{"Offline preview", "Yandex Cloud", `Profile "dev"`, "b1g0123456789abcdef0", "cluster lab", "managed 1.34", "203.0.113.10/32", "workers: 2", "2 vCPU", "4 GiB", "SSD", "Public IPs", "k8s.clusters.agent", "vpc.publicAdmin", "container-registry.images.puller", "Assumptions", "RUB/month", "--run"} {
		if !strings.Contains(text, field) || prompts != "" {
			t.Fatalf("missing %q: %s %s", field, text, prompts)
		}
	}
	for _, extra := range []string{"--ha", "--version latest", "--workers 0x2", "--zone ru-central1-c", "--admin-cidr 0.0.0.0/0", "--name bad-", "--identity secret", "--ask=approve", "--yes", "free text"} {
		out, prompt := compatRun(t, append(args, strings.Fields("--run "+extra)...), "", 2)
		if out != "" || strings.Contains(prompt, "Type yes") || strings.Contains(prompt, "secret") {
			t.Fatal(extra, out, prompt)
		}
	}
	out, prompt := compatRun(t, append(args, "--run", "--destroy", "--json"), "no\n", 2)
	if out != "" || !strings.Contains(prompt, "destroy recorded") || !strings.Contains(prompt, "Type yes") || strings.Contains(prompt, "Type approve") {
		t.Fatal(out, prompt)
	}
	if _, err := os.Stat(filepath.Dir(cfg)); !os.IsNotExist(err) {
		t.Fatal("preview or refusal touched the stack directory:", err)
	}
}

func TestProvisionK3sJSON(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	args := strings.Fields("provision --json --mode k3s --name test --zone ru-central1-b --workers 3 --ha --admin-cidr 192.0.2.1/32 --version v1.34.3+k3s1" + provisionScope)
	key := filepath.Join(t.TempDir(), "private-file")
	args = append(args, "--public-key", key+".pub", "--identity", key, "--known-hosts", key+".hosts")
	var create, destroy provisionReport
	for _, r := range []*provisionReport{&create, &destroy} {
		if r == &destroy {
			args = append(args, "--destroy")
		}
		raw, prompts := compatRun(t, args, "", 0)
		if prompts != "" || strings.Contains(raw, "private-file") || json.Unmarshal([]byte(raw), r) != nil ||
			r.Command != "provision" || r.Status != "preview" || r.Spec.Mode != "k3s" || len(r.Zones) != 3 || len(r.Steps) == 0 ||
			!strings.Contains(r.Estimate, "RUB/month") || !strings.Contains(r.PublicIPs, "6 IPv4") {
			t.Fatal(raw, prompts)
		}
	}
	slices.Reverse(destroy.Steps)
	if create.Destroy || !destroy.Destroy || create.Steps[0].Key != "network" || !slices.Equal(create.Steps, destroy.Steps) {
		t.Fatal("wrong creation or removal order")
	}
}

func TestProvisionSavedPair(t *testing.T) {
	path := isolatedConfig(t)
	var cfg config.Settings
	cfg.Connections.Yandex = config.Scope{Account: "saved-team", Location: "b1g0123456789abcdef0"}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	for _, flags := range []string{"", " --saved --profile other", " --saved --folder b1g1234567890abcdef0"} {
		compatRun(t, strings.Fields(managedProvision+flags), "", 2)
	}
	for flags, profile := range map[string]string{" --saved": "saved-team", " --saved" + provisionScope: "dev"} {
		out, _ := compatRun(t, strings.Fields(managedProvision+flags), "", 0)
		if !strings.Contains(out, `Profile "`+profile+`"`) {
			t.Fatal(out)
		}
	}
	_, prompts := compatRun(t, []string{"chat", "--provider", "offline", "--saved", "/do destroy"}, "managed\nlab\nru-central1-a\n2\nнет\n203.0.113.10/32\n1.34\nno\n", 2)
	if !strings.Contains(prompts, `Profile "saved-team"`) || !strings.Contains(prompts, "destroy recorded") {
		t.Fatal(prompts)
	}
}

func TestProvisionExactApproval(t *testing.T) {
	id := strings.Repeat("a", 64)
	spec := source.ClusterSpec{Mode: "managed", Profile: "dev", Folder: "b1g0123456789abcdef0", Name: "lab", Zone: "ru-central1-a", Workers: 2, AdminCIDR: "203.0.113.10/32", Version: "1.34"}
	for _, tc := range []struct {
		input                string
		read, approved, json bool
	}{
		{"no\napprove " + id + "\n", false, false, false},
		{"yes\nyes\n", true, false, false},
		{"yes\napprove " + strings.Repeat("b", 64) + "\n", true, false, true},
		{"yes\n approve " + id + "\n", true, false, true},
		{"yes\napprove " + id, true, false, true},
		{"yes\napprove " + id + "\r\n", true, true, true},
		{"yes\napprove " + id + "\n", true, true, false},
	} {
		var out, prompts strings.Builder
		c := chat{reader: bufio.NewReader(strings.NewReader(tc.input)), out: &out, prompts: &prompts}
		o := provisionOptions{spec: spec, run: true, json: tc.json}
		called := false
		err := o.execute(t.Context(), &c, func(ctx context.Context, got source.ClusterSpec, destroy bool, confirm func(context.Context, string) string, progress func(string)) (change.ProvisionResult, error) {
			called = true
			if got != spec || destroy {
				t.Fatal("unexpected target")
			}
			progress("preflight complete")
			answer := confirm(ctx, id)
			if answer == "" {
				return change.ProvisionResult{Status: "declined", PlanID: id}, errors.New("declined")
			}
			if answer != id {
				t.Fatal("unmatched ID passed to change engine")
			}
			return change.ProvisionResult{Status: "verified", PlanID: id, Completed: 10, Kubeconfig: "stack-file"}, nil
		})
		if called != tc.read || (err == nil) != tc.approved || strings.Contains(prompts.String(), "Type approve "+id) != tc.read ||
			strings.Contains(prompts.String(), "preflight complete") != tc.read || strings.Contains(out.String(), "stack-file") != tc.approved ||
			tc.json && !json.Valid([]byte(out.String())) {
			t.Fatal(tc, err, out.String(), prompts.String())
		}
	}
}

func TestChatProvisionLocalFields(t *testing.T) {
	for _, q := range []string{
		"Create infrastructure from scratch in Yandex Cloud",
		"Разверни мне инфраструктуру с нуля в Яндекс Облаке",
		"Подними инфраструктуру с нуля",
		"Create a k3s cluster named prod with 10 workers", "Создай кластер prod", "/do provision",
		"Destroy the cluster prod", "Удали кластер prod",
	} {
		var out, prompts strings.Builder
		c := chat{out: &out, prompts: &prompts, reader: bufio.NewReader(strings.NewReader("managed\ndev\nb1g0123456789abcdef0\nlab\nru-central1-a\n2\nno\n203.0.113.10/32\n1.34\nno\n"))}
		c.complete = func(context.Context, string, string) (*advisor.Advice, error) {
			t.Fatal("sent a local workflow to the model")
			return nil, nil
		}
		err := c.turn(t.Context(), q)
		preview, _, offered := strings.Cut(prompts.String(), "Type yes")
		if err == nil || out.Len() != 0 || !offered || strings.Contains(preview, "prod") || strings.Contains(prompts.String(), "Type approve") {
			t.Fatal(q, err, out.String(), prompts.String())
		}
		for _, want := range []string{`Profile "dev" | folder b1g0123456789abcdef0 | cluster lab | managed 1.34`, "ru-central1-a", "workers: 2", "203.0.113.10/32", "RUB/month", "Число рабочих узлов", "План:"} {
			if !strings.Contains(preview, want) {
				t.Fatalf("%q missing before confirmation: %s", want, preview)
			}
		}
	}
}

func TestChatK3sProvision(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	key := filepath.Join(t.TempDir(), "private-file")
	args := []string{"chat", "--provider", "offline", "--yandex-profile", "dev", "--yandex-folder", "b1g0123456789abcdef0", "/do provision"}
	answers := []string{"k3s", "lab", "ru-central1-b", "3", "да", "192.0.2.1/32", "v1.34.3+k3s1", key + ".pub", key, key + ".hosts", "no", ""}
	_, prompts := compatRun(t, args, strings.Join(answers, "\n"), 2)
	if !strings.Contains(prompts, "cluster lab | k3s v1.34.3+k3s1") || !strings.Contains(prompts, "6 IPv4") || !strings.Contains(prompts, "Type yes") || strings.Contains(prompts, "private-file") {
		t.Fatal(prompts)
	}
}
