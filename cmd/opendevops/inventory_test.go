package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCloudScopeAndConfirmation(t *testing.T) {
	isolatedConfig(t)
	const folder = "b1g00000000000000000"
	args := []string{"plan", "--yandex-profile", "lab", "--yandex-folder", folder,
		"--selectel-cloud", "selectel-lab", "--selectel-region", "ru-3", "--vk-cloud", "vk-lab", "--vk-region", "RegionOne"}
	out, _ := compatRun(t, append(args, "Проверь ВМ в Яндексе, профиль from-prose"), "", 0)
	if !strings.Contains(out, "profile: lab, folder: "+folder) || strings.Contains(out, "from-prose") || strings.Contains(out, "-lab") {
		t.Fatal(out)
	}
	_, prompts := compatRun(t, append(args, "--run", "Проверь Яндекс, Селектел и ВК"), "no\n", 2)
	if strings.Count(prompts, "[planned]") != 3 || !strings.Contains(prompts, "cancelled") ||
		!strings.Contains(prompts, "selectel-lab") || !strings.Contains(prompts, "vk-lab") {
		t.Fatal(prompts)
	}
	_, prompts = compatRun(t, append(args, "--aws-profile", "lab", "--run", "Check VMs"), "", 2)
	if !strings.Contains(prompts, "--aws-region") || strings.Contains(prompts, "Type yes") {
		t.Fatal("an incomplete scope must not be silently skipped", prompts)
	}
	for _, scope := range [][]string{
		{}, {"--vk-cloud", "test"}, {"--vk-cloud", "test", "--vk-region", "--help"},
		{"--vk-cloud", "lab", "--vk-region", "RegionOne", "--selectel-cloud", "lab"},
		{"--vk-cloud", "lab", "--vk-region", "RegionOne", "--snapshots", "missing"},
		{"--vk-cloud", "lab", "--cloud-snapshots", "missing"},
	} {
		a := append([]string{"plan", "--run"}, scope...)
		out, prompts := compatRun(t, append(a, "Check VK --vk-cloud from-prose"), "", 2)
		if strings.Contains(prompts, "Type yes") || strings.Contains(out+prompts, "from-prose") {
			t.Fatal(out, prompts)
		}
	}
}

func TestCloudPartialReport(t *testing.T) {
	isolatedConfig(t)
	dir := t.TempDir()
	for file, data := range map[string]string{
		"yandex.json": `[]`, "selectel.json": `[{"Status":"ERROR"}]`, "vk.json": `{"secret":"synthetic-private"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, prompts := compatRun(t, []string{"plan", "--cloud-snapshots", dir, "--run", "--ask", "Explain", "--json",
		"--fail-on-finding", "Check AWS, Yandex Cloud, Selectel and VK Cloud"}, "yes\n", 2)
	var report taskReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Inventory) != 2 ||
		report.Inventory[0].Total != 0 || report.Inventory[1].Failed != 1 || report.Steps[0].Status != "failed" ||
		report.Steps[3].Status != "failed" || report.Advice != nil || len(report.Findings) != 1 ||
		strings.Contains(out+prompts, "synthetic-private") || !strings.Contains(prompts, "2 of 4 checks failed") {
		t.Fatal(out, prompts, err)
	}
}

func TestCloudAgentPrivacyAndRerun(t *testing.T) {
	path := isolatedConfig(t)
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body := string(data)
		if strings.Contains(body, "synthetic-private") || strings.Contains(body, "examples") || strings.Contains(body, "SHUTOFF") {
			t.Error("inventory leaked to model")
		}
		switch calls.Add(1) {
		case 1:
			if !strings.Contains(body, `"enum":["aws","gcp","azure","yandex","selectel","vk"]`) {
				t.Error("expected only the attached six cloud checks")
			}
			io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"inspect","arguments":{"checks":["yandex","selectel","vk"]}}}]}}]}`)
		case 2:
			if !strings.Contains(body, "CLOUD001") || !strings.Contains(body, "CLOUD002") {
				t.Error("missing cloud observation")
			}
			io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"Verify provider events."}}]}`)
		default:
			t.Error("unexpected model request")
		}
	}))
	defer model.Close()
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test")
	t.Setenv("OPENDEVOPS_LOCAL_URL", model.URL+"/v1")
	scope := []string{"chat", "--cloud-snapshots", "../../examples/cloud"}
	out, prompts := compatRun(t, append(scope, "--provider", "local", "--save", "--agent", "Check virtual machines"), "yes\n", 0)
	if calls.Load() != 2 || strings.Count(prompts, "Type yes") != 1 || !strings.Contains(out, "vk | VMs: 3") ||
		strings.Contains(out+prompts, "synthetic-private") {
		t.Fatal(out, prompts)
	}
	id := savedID(t, out)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "sessions", id+".json"))
	if err != nil || strings.Contains(string(data), "synthetic-private") || strings.Contains(string(data), "examples") {
		t.Fatal("expected redacted session", err)
	}
	_, prompts = compatRun(t, []string{"chat", "--resume", id, "/rerun"}, "", 2)
	if strings.Contains(prompts, "Type yes") || !strings.Contains(prompts, "--yandex-profile") {
		t.Fatal(prompts)
	}
	out, prompts = compatRun(t, append(scope, "--resume", id, "/rerun"), "yes\n", 0)
	if !strings.Contains(out, "CLOUD001: 2 -> 2") || !strings.Contains(out, "CLOUD002: 1 -> 1") || strings.Count(prompts, "Type yes") != 1 {
		t.Fatal(out, prompts)
	}
}
