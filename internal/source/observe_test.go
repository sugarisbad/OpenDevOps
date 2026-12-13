package source

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestObserveOfflineValidation(t *testing.T) {
	t.Setenv("PATH", "")
	base := ObserveSpec{Kubeconfig: filepath.Join(t.TempDir(), "absent"), Context: "kind", Namespace: "lab", Name: "demo", AdminSecret: "admin-auth"}
	for _, bad := range []func(*ObserveSpec){
		func(s *ObserveSpec) { s.Kubeconfig = "relative" },
		func(s *ObserveSpec) { s.Namespace = "kube-system" },
		func(s *ObserveSpec) { s.Name = "demo\n" },
		func(s *ObserveSpec) { s.AdminSecret = "" },
		func(s *ObserveSpec) { s.SlackSecret = "https://example.org/hook" },
		func(s *ObserveSpec) { s.TelegramSecret = "bot" },
		func(s *ObserveSpec) { s.TelegramChatID = -10 },
		func(s *ObserveSpec) { s.TelegramSecret = "bot"; s.TelegramChatID = 1 << 52 },
		func(s *ObserveSpec) { s.TelegramSecret = "bot"; s.TelegramChatID = 1; s.SlackSecret = "bot" },
		func(s *ObserveSpec) { s.SlackSecret = s.AdminSecret },
	} {
		s := base
		bad(&s)
		if got, err := s.Objects(); err == nil || got != nil {
			t.Fatal("invalid monitoring target accepted")
		}
	}
}

func TestObserveImmutablePayloadRecovery(t *testing.T) {
	s := ObserveSpec{Kubeconfig: filepath.Join(t.TempDir(), "absent"), Context: "kind", Namespace: "lab", Name: "demo", AdminSecret: "admin-auth", TelegramSecret: "bot-token", TelegramChatID: -1234}
	objects, err := s.Objects()
	if err != nil || len(objects) != 9 {
		t.Fatal(len(objects), err)
	}
	c := PlatformClient{spec: s.target(), objects: objects}
	body, err := c.manifest(0, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"none", "annotation", "added", "modified", "binary", "mutable"} {
		var got PlatformObject
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		meta := got["metadata"].(PlatformObject)
		meta["uid"] = "config-uid"
		data := got["data"].(PlatformObject)
		switch change {
		case "annotation":
			delete(meta, "annotations")
		case "added":
			data["other"] = "new"
		case "modified":
			data["alertmanager.yml"] = "other"
		case "binary":
			got["binaryData"] = PlatformObject{"new": "YQ=="}
		case "mutable":
			got["immutable"] = false
		}
		raw, _ := json.Marshal(got)
		r, err := c.inspect(body, raw)
		if (err == nil) != (change == "none") || err == nil && (r.UID != "config-uid" || len(r.SpecHash) != 64) {
			t.Fatalf("%s: %+v %v", change, r, err)
		}
	}
}
