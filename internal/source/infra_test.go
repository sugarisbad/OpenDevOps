package source

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

func TestInfraRegionalInputs(t *testing.T) {
	s := InfraSpec{Cloud: "vk", Account: strings.Repeat("a", 32), Region: "RegionOne", Name: "demo", Mode: "managed", Workers: 2, Version: "1.34", NodeHourlyCents: 5, AdminCIDR: "203.0.113.8/32", Output: filepath.Join(t.TempDir(), "project")}
	const node = "00000000-0000-4000-8000-000000000001"
	const master = "00000000-0000-4000-8000-000000000002"
	const image = "00000000-0000-4000-8000-000000000004"
	s.AvailabilityZone, s.NodeFlavor, s.MasterFlavor = "MS1", node, "master-id"
	if s.Validate() == nil {
		t.Fatal("accepted a non-UUID VK Cloud flavor")
	}
	s.MasterFlavor = master
	check := func(want map[string]string) {
		t.Helper()
		files, err := s.Files()
		var got map[string]string
		if err != nil || json.Unmarshal([]byte(files["terraform.tfvars.json"]), &got) != nil || !maps.Equal(got, want) {
			t.Fatalf("regional inputs: %v, %v", got, err)
		}
		for k := range got {
			if !strings.Contains(files["main.tf"], `variable "`+k+`"`) {
				t.Fatal("undeclared variable", k)
			}
		}
	}
	check(map[string]string{"availability_zone": "MS1", "node_flavor_id": node, "master_flavor_id": master})
	s.Mode, s.Version, s.MasterFlavor, s.UbuntuImage = "k3s", "v1.34.3+k3s1", "", image
	check(map[string]string{"availability_zone": "MS1", "node_flavor_id": node, "ubuntu_image_id": image})
	s.Cloud, s.Region, s.AvailabilityZone = "selectel", "ru-7", "ru-7a"
	s.NodeFlavor, s.UbuntuImage = "node-id", "image-id"
	check(map[string]string{"availability_zone": "ru-7a", "flavor_id": "node-id", "ubuntu_image_id": "image-id"})
	for _, bad := range []string{"", "${var.private}", "token-example", "abc\nother"} {
		s.NodeFlavor = bad
		if files, err := s.Files(); err == nil || files != nil {
			t.Fatal("accepted invalid regional input")
		}
	}
	s.Mode, s.Version, s.NodeFlavor, s.UbuntuImage, s.VolumeType = "managed", "1.34", "", "", "fast.ru-7a"
	check(map[string]string{"availability_zone": "ru-7a", "volume_type": "fast.ru-7a"})
	s.MasterFlavor = "unused"
	if s.Validate() == nil {
		t.Fatal("discarded an operator input")
	}
}

func TestInfraBoundaries(t *testing.T) {
	s := InfraSpec{Cloud: "aws", Account: "123456789012", Region: "us-east-1", Mode: "managed", Workers: 2,
		Name: "lab", Version: "1.34", NodeHourlyCents: 10, ControlHourlyCents: 5, AdminCIDR: "203.0.113.9/32", Output: filepath.Join(t.TempDir(), "project")}
	for _, bad := range []func(*InfraSpec){
		func(s *InfraSpec) { s.Output = "relative" }, func(s *InfraSpec) { s.Workers = 13 },
		func(s *InfraSpec) { s.Name = "dev${var.other}" }, func(s *InfraSpec) { s.Region = "us-east-1\n" },
		func(s *InfraSpec) { s.Account = "default" }, func(s *InfraSpec) { s.AdminCIDR = "0.0.0.0/0" },
		func(s *InfraSpec) { s.AdminCIDR = "10.0.0.1/32" }, func(s *InfraSpec) { s.NodeHourlyCents = 0 },
		func(s *InfraSpec) { s.ControlHourlyCents = -1 }, func(s *InfraSpec) { s.Version = "latest" },
		func(s *InfraSpec) { s.Mode = "k3s"; s.Version = "v1.34.3+k3s1" }, func(s *InfraSpec) { s.Cloud = "other" },
	} {
		tgt := s
		bad(&tgt)
		if got, err := tgt.Files(); err == nil || got != nil || tgt.Estimate() != "" {
			t.Fatal("accepted invalid project")
		}
	}
	if !strings.Contains(s.Estimate(), "USD 182.50/month") {
		t.Fatal(s.Estimate())
	}
	s.Mode, s.Version, s.ControlHourlyCents = "k3s", "v1.34.3+k3s1", 0
	if !strings.Contains(s.Estimate(), "USD 219.00/month") {
		t.Fatal(s.Estimate())
	}
	for _, region := range []string{"cn-north-1", "us-gov-west-1", "us-iso-east-1", "eusc-de-east-1"} {
		s.Region = region
		if files, err := s.Files(); err == nil || files != nil {
			t.Errorf("rendered a commercial Ubuntu image lookup for %s", region)
		}
	}
}

func TestInfraDeterministicProjects(t *testing.T) {
	t.Setenv("PATH", "")
	for _, tc := range []struct{ cloud, account, region string }{
		{"aws", "123456789012", "eu-west-1"}, {"gcp", "lab-project", "us-central1-a"},
		{"azure", "00000000-0000-0000-0000-000000000001", "westeurope"},
		{"selectel", strings.Repeat("a", 32), "ru-3"}, {"vk", strings.Repeat("b", 32), "RegionOne"},
	} {
		s := InfraSpec{Cloud: tc.cloud, Account: tc.account, Region: tc.region, Mode: "managed", Workers: 2, Name: "lab",
			Version: "1.34", NodeHourlyCents: 10, AdminCIDR: "203.0.113.9/32", Output: filepath.Join(t.TempDir(), "project")}
		for _, mode := range []string{"managed", "k3s"} {
			s.Mode = mode
			if mode == "k3s" {
				s.Version = "v1.34.3+k3s1"
			}
			files, err := s.Files()
			other, err2 := s.Files()
			tf := files["main.tf"]
			if err != nil || err2 != nil || !maps.Equal(files, other) || !strings.Contains(tf, s.Account) ||
				strings.Contains(tf, "provisioner ") || strings.Contains(tf, "local-exec") ||
				!strings.Contains(tf, "required_providers") || !strings.Contains(files[".gitignore"], "*.tfstate") ||
				(files["bootstrap.yml"] != "") != (mode == "k3s") {
				t.Fatalf("invalid %s %s project: %v %v", tc.cloud, mode, err, err2)
			}
			if mode == "k3s" && (!strings.Contains(tf, "k3s_nodes") || !strings.Contains(tf, s.AdminCIDR) || !strings.Contains(files["bootstrap.yml"], s.Version)) {
				t.Errorf("incomplete K3s project for %s", tc.cloud)
			}
		}
	}
}
