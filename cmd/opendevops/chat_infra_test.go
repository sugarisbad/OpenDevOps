package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestChatInfraLocalFields(t *testing.T) {
	output := filepath.Join(t.TempDir(), "local project")
	checkDeliveryDialog(t, []string{"Разверни кластер в Selectel"},
		[]string{"selectel", strings.Repeat("a", 32), "ru-7", "lab", "managed", "2", "203.0.113.8/32", "1.34", "5", "10", "ru-7a", "fast.ru-7a", output, "no", ""},
		[]string{"Availability zone", "Worker volume type", "terraform.tfvars.json", "VPN", "USD 146.00/month"})
	// The named cloud is only a routing hint. Deliberately choose another one.
	checkDeliveryDialog(t, []string{"Create cloud infrastructure", "Разверни инфраструктуру в облаке",
		"Create a cluster in AWS named untrusted-target", "Разверни кластер в Selectel", "/do infra"},
		[]string{"gcp", "lab-project", "us-central1-a", "lab", "managed", "2", "203.0.113.8/32", "1.34", "10", "5", output, "no", ""},
		[]string{"Local workflow: infra", "Cloud / Облако", "Cloud: gcp", "lab-project", "us-central1-a", "Cluster: lab",
			"workers: 2", "203.0.113.8/32", "USD 182.50/month", "main.tf", output, "локального проекта"})
	checkDeliveryDialog(t, []string{"Deploy a k3s cluster on VK Cloud"},
		[]string{"aws", "123456789012", "eu-west-1", "demo", "k3s", "2", "203.0.113.8/32", "v1.34.3+k3s1", "10", output, "no", ""},
		[]string{"Cloud: aws", "123456789012", "eu-west-1", "v1.34.3+k3s1", "USD 219.00/month", "bootstrap.yml", "Ansible", output})
}

func TestChatInfraBoundaries(t *testing.T) {
	isolatedConfig(t)
	for _, flag := range []string{"--snapshots", "--cloud-snapshots", "--linux-snapshots"} {
		_, prompts := compatRun(t, []string{"chat", "--provider", "offline", flag, "missing", "Create a cluster in AWS"}, "yes\n", 2)
		if !strings.Contains(prompts, "changes are disabled") || strings.Contains(prompts, "Local workflow") {
			t.Fatal(prompts)
		}
	}
	_, prompts := compatRun(t, []string{"chat", "--provider", "offline", "Разверни кластер в Selectel"}, "\n", 2)
	if !strings.Contains(prompts, "Cloud / Облако") || !strings.Contains(prompts, "workflow cancelled") || strings.Contains(prompts, "Type yes") {
		t.Fatal(prompts)
	}
}
