package main

import (
	"strings"
	"testing"
)

func TestChatObserveLocalFields(t *testing.T) {
	path := t.TempDir()
	checkDeliveryDialog(t, []string{"Set up monitoring in untrusted-target", "Настрой мониторинг", "/do observe"},
		[]string{path, "lab", "metrics", "demo", "admin-ref", "slack-ref", "tg-ref", "-100123", "no", ""},
		[]string{"Имя стека мониторинга", path, `Context "lab"`, "namespace metrics", "admin-ref", "slack-ref", "tg-ref", "-100123", "external notifications"})
	checkDeliveryDialog(t, []string{"/do observe"},
		[]string{path, "lab", "metrics", "demo", "admin-ref", "", "", "no", ""},
		[]string{"External notifications are disabled"})
}

func TestChatOpsLocalFields(t *testing.T) {
	path := t.TempDir()
	checkDeliveryDialog(t, []string{"Verify cluster readiness in untrusted-target", "Проверь готовность кластера", "/do verify-cluster"},
		[]string{path, "lab", "2", "v1.34.3+k3s1", "no", ""},
		[]string{path, `Context "lab"`, "2 Ready workers", "v1.34.3+k3s1", "kube-system", "kube-dns", "read-only"})
	checkDeliveryDialog(t, []string{"Plan cluster maintenance for untrusted-target", "Спланируй обслуживание кластера", "/do ops"},
		[]string{path, "lab", "worker-a", "1.33", "12", "no", ""},
		[]string{"Узел для обслуживания", path, `Context "lab"`, "worker-a", "1.33", "12 USD cents", "read-only"})
	checkDeliveryDialog(t, []string{"/do ops"}, []string{path, "lab", "", "", "", "no", ""}, []string{"read-only", "all nodes"})
}

func TestChatObserveOpsBoundaries(t *testing.T) {
	isolatedConfig(t)
	for _, request := range []string{"Настрой мониторинг", "Plan cluster maintenance", "Проверь готовность кластера"} {
		for _, flag := range []string{"--snapshots", "--cloud-snapshots", "--linux-snapshots"} {
			_, prompts := compatRun(t, []string{"chat", "--provider", "offline", flag, "missing", request}, "yes\n", 2)
			if !strings.Contains(prompts, "disabled in snapshot chat") || strings.Contains(prompts, "Local workflow") {
				t.Fatal(prompts)
			}
		}
	}
}
