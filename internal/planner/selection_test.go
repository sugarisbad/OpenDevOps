package planner

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func selectedKinds(p Plan) []Kind {
	var kinds []Kind
	for _, step := range p.Steps {
		kinds = append(kinds, step.Kind)
	}
	return kinds
}

func TestMatchBeforeTargetSelection(t *testing.T) {
	request := "Flux HelmRelease, Terraform, поды, Helm и деплой"
	want := []Kind{Pods, Events, Releases, Terraform, HelmRelease}
	opts := Options{}
	if got := opts.Match(request); !slices.Equal(got, want) {
		t.Fatalf("Match(%q) = %v; want %v", request, got, want)
	}
	if got := opts.Match("Flux Kustomization and HelmRelease"); !slices.Equal(got, []Kind{Flux, HelmRelease}) {
		t.Fatalf("unexpected GitOps selection: %v", got)
	}
	if got := opts.Match("help"); len(got) != 0 {
		t.Fatalf("unexpected selection: %v", got)
	}
	if _, err := Build("help", Options{}); err == nil || !strings.Contains(err.Error(), "mention Git, Docker") {
		t.Fatalf("missing selection guidance: %v", err)
	}
}

func TestSelectExactChecks(t *testing.T) {
	p, err := Select([]Kind{HelmRelease, Flux, Pods, Docker, Pods, Git, Docker}, Options{Name: "checkout"})
	if err != nil {
		t.Fatal(err)
	}
	// Explicit kinds don't expand "pods" into events or collapse Flux into HelmRelease.
	if got := selectedKinds(p); !slices.Equal(got, []Kind{Git, Docker, Pods, Flux, HelmRelease}) {
		t.Fatalf("unexpected selection: %v", got)
	}
	if p.ValidateRun() == nil || !strings.Contains(p.Steps[2].Target, "namespace: default") {
		t.Fatalf("expected a preview awaiting explicit context: %+v", p.Steps)
	}
}

func TestSelectPreviewWithMissingFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	opts := Options{
		Snapshots: dir, Namespace: "dev", Name: "checkout",
		TerraformFile: filepath.Join(dir, "tf.json"),
		OpenTofuFile:  filepath.Join(dir, "tofu.json"),
		AnsibleFile:   filepath.Join(dir, "ansible.json"),
	}
	p, err := Select([]Kind{ArgoCD, OpenTofu, Ansible, Terraform, Releases, Events}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if got := selectedKinds(p); !slices.Equal(got, []Kind{Events, Releases, Terraform, OpenTofu, Ansible, ArgoCD}) {
		t.Fatalf("unexpected selection: %v", got)
	}
	if p.Steps[0].Target != filepath.Join(dir, "events.json")+" (namespace: dev)" ||
		p.Steps[2].Target != opts.TerraformFile || p.Steps[3].Target != opts.OpenTofuFile ||
		p.Steps[4].Target != opts.AnsibleFile {
		t.Fatalf("incorrect targets: %+v", p.Steps)
	}
}

func TestSelectRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		kinds []Kind
		opts  Options
	}{
		{nil, Options{}},
		{[]Kind{Git, ""}, Options{}},
		{[]Kind{Git, "Docker"}, Options{}},
		{[]Kind{"pods --context prod"}, Options{}},
		{[]Kind{"rollout"}, Options{}},
		{[]Kind{"../pods"}, Options{Snapshots: "fixtures"}},
		{[]Kind{Events}, Options{Namespace: "-A"}},
		{[]Kind{Pods}, Options{Context: "dev\nprod"}},
		{[]Kind{Releases}, Options{Context: "dev", Snapshots: "fixtures"}},
		{[]Kind{Git}, Options{Snapshots: "fixtures"}},
		{[]Kind{Docker}, Options{Snapshots: "fixtures"}},
		{[]Kind{Terraform}, Options{}},
		{[]Kind{OpenTofu}, Options{OpenTofuFile: "-"}},
		{[]Kind{Ansible}, Options{AnsibleFile: "bad\x00file"}},
		{[]Kind{Git}, Options{TerraformFile: "unused.json"}},
		{[]Kind{Pods}, Options{Name: "checkout"}},
		{[]Kind{Pods, ArgoCD}, Options{}},
		{[]Kind{Pods, Flux}, Options{Name: "../checkout"}},
	} {
		if p, err := Select(tc.kinds, tc.opts); err == nil || len(p.Steps) != 0 {
			t.Errorf("Select(%q, %+v) = %+v, %v; want error and no steps", tc.kinds, tc.opts, p, err)
		}
	}
}

func TestBuildRussianIntent(t *testing.T) {
	for _, tc := range []struct {
		request string
		want    []Kind
	}{
		{"проверь контейнеры", []Kind{Docker}},
		{"Статус контейнеров в Докере?", []Kind{Docker}},
		{"почему упал деплой", []Kind{Pods, Events, Releases}},
		{"Почему не удалось развёртывание?", []Kind{Pods, Events, Releases}},
		{"проверь изменения в репозитории", []Kind{Git}},
		{"Посмотри последние коммиты и изменения в коде", []Kind{Git}},
		{"проверь поды", []Kind{Pods, Events}},
		{"События в кластере Кубернетес", []Kind{Pods, Events}},
		{"ПРОВЕРЬ РЕЛИЗЫ!", []Kind{Releases}},
		{"Проверь чарт под Helm", []Kind{Releases}},
		{"Проверь поды, Docker и гит перед выкаткой", []Kind{Git, Docker, Pods, Events, Releases}},
	} {
		p, err := Build(tc.request, Options{})
		if got := selectedKinds(p); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("Build(%q) = %v, %v; want %v", tc.request, got, err, tc.want)
		}
	}
	for _, request := range []string{"под нагрузкой", "подо мной", "проверь подключение", "подытожь результаты"} {
		if _, err := Build(request, Options{}); err == nil {
			t.Errorf("matched unrelated request %q", request)
		}
	}
}

func TestDirectSelectionBeforeModelRouting(t *testing.T) {
	opts := Options{}
	if !slices.Equal(opts.DirectMatch("Проверь контейнеры"), []Kind{Docker}) ||
		!slices.Equal(opts.DirectMatch("Why are my containers unhealthy?"), []Kind{Docker}) ||
		!slices.Equal(opts.DirectMatch("Почему упал деплой?"), []Kind{Pods, Events, Releases}) ||
		!slices.Equal(opts.DirectMatch("Investigate the failed rollout"), []Kind{Pods, Events, Releases}) {
		t.Fatal("explicit checks must not depend on the language model")
	}
	for _, line := range []string{"Check Git but not Docker", "Проверь только Git, без Docker", "What is Helm?", "Why did it fail?"} {
		if got := opts.DirectMatch(line); len(got) != 0 {
			t.Errorf("should defer %q to the model, got %v", line, got)
		}
	}
}

func TestScopedTelemetryTerms(t *testing.T) {
	var opts Options
	if got := opts.Match("Check Docker logs"); !slices.Equal(got, []Kind{Docker}) {
		t.Fatal(got)
	}
	opts.PrometheusURL, opts.LokiURL = "https://metrics.example", "https://logs.example"
	if got := opts.DirectMatch("Проверь метрики и логи"); !slices.Equal(got, []Kind{Prometheus, Loki}) {
		t.Fatal(got)
	}
	opts = Options{Snapshots: "fixtures", Until: "2026-01-15T12:15:00Z"}
	if got := opts.Match("Check metrics, logs and annotations"); !slices.Equal(got, []Kind{Prometheus, Loki, Grafana}) {
		t.Fatal(got)
	}
}
