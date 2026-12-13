package source

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func platformTestSpec(t *testing.T) PlatformSpec {
	t.Helper()
	return PlatformSpec{Kubeconfig: filepath.Join(t.TempDir(), "missing"), Context: "lab", Namespace: "staging", Name: "demo",
		Image: "registry.example.org/team/service@sha256:" + strings.Repeat("a", 64), Port: 8080, Replicas: 2, MaxReplicas: 4}
}

func TestPlatformOfflineBounds(t *testing.T) {
	t.Setenv("PATH", "")
	base := platformTestSpec(t)
	for _, bad := range []func(*PlatformSpec){
		func(s *PlatformSpec) { s.Namespace = "kube-system" },
		func(s *PlatformSpec) { s.Context = "--other" },
		func(s *PlatformSpec) { s.Kubeconfig = "relative" },
		func(s *PlatformSpec) { s.Image = "docker.io/example:latest" },
		func(s *PlatformSpec) { s.Image = "secret@" + s.Image },
		func(s *PlatformSpec) { s.Port = 65536 },
		func(s *PlatformSpec) { s.MaxReplicas = s.Replicas },
		func(s *PlatformSpec) { s.TLSSecret = "tls" },
		func(s *PlatformSpec) { s.ExternalDNS = true },
		func(s *PlatformSpec) { s.Host = "127.0.0.1"; s.IngressClass = "nginx" },
		func(s *PlatformSpec) { s.PullSecret = "sk-sensitive" },
		func(s *PlatformSpec) { s.StorageGiB = 10 },
		func(s *PlatformSpec) { s.Database = "mysql"; s.StorageGiB = 5 },
		func(s *PlatformSpec) { s.RestoreFrom = "source" },
	} {
		s := base
		bad(&s)
		if objects, err := s.Objects(); err == nil || objects != nil {
			t.Errorf("accepted invalid platform: %+v", s)
		}
	}
}

func TestPlatformAdmissionAndDrift(t *testing.T) {
	s := platformTestSpec(t)
	objects, err := s.Objects()
	if err != nil {
		t.Fatal(err)
	}
	c := PlatformClient{spec: s, objects: objects}
	body, err := c.manifest(1, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	var live PlatformObject
	if json.Unmarshal(body, &live) != nil {
		t.Fatal("malformed request")
	}
	meta := live["metadata"].(PlatformObject)
	meta["uid"] = "app-uid"
	spec := live["spec"].(PlatformObject)
	spec["revisionHistoryLimit"] = 10
	inspect := func(valid bool) PlatformRecord {
		t.Helper()
		data, _ := json.Marshal(live)
		rec, err := c.inspect(body, data)
		if (err == nil) != valid {
			t.Fatalf("valid=%t, record=%v err=%v", valid, rec, err)
		}
		return rec
	}
	original := inspect(true)
	spec["replicas"] = 4
	if inspect(true) != original {
		t.Fatal("HPA-owned field treated as drift")
	}
	spec["replicas"] = 5
	inspect(false)
	spec["replicas"] = 2
	spec["revisionHistoryLimit"] = 9
	if inspect(true) == original {
		t.Fatal("missed change to admitted fields")
	}
	meta["namespace"] = "other"
	inspect(false)
	meta["namespace"] = s.Namespace
	delete(meta, "annotations")
	inspect(false)
}
