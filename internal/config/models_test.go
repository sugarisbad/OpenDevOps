package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateLocalURL(t *testing.T) {
	for _, url := range []string{
		"http://127.0.0.1:11434/v1",
		"http://localhost:1/v1/",
		"http://[::1]:65535/v1",
	} {
		if err := ValidateLocalURL(url); err != nil {
			t.Errorf("valid loopback URL rejected: %v", err)
		}
	}
	if ValidateLocalURL("") == nil {
		t.Fatal("empty URL is only valid as an unset preference")
	}
	for _, url := range []string{
		"https://localhost:80/v1", "http://localhost/v1", "http://localhost:/v1",
		"http://localhost:0/v1", "http://localhost:65536/v1", "http://localhost:+1/v1",
		"http://localhost:http/v1", "http://127.0.0.2:80/v1", "http://0.0.0.0:80/v1",
		"http://[::ffff:127.0.0.1]:80/v1", "http://localhost.example:80/v1",
		"http://localhost:80@other:80/v1", "http://user:" + fakeKey + "@localhost:80/v1",
		"http://localhost:80/v1?", "http://localhost:80/v1#", "http://localhost:80/v1?key=" + fakeKey,
		"http://localhost:80/v1#" + fakeKey, "http://localhost:80/%761", "http://localhost:80/v1//",
		"http://localhost:80/v1/../v1", "http://localhost:80/v1\n",
	} {
		requirePrivateError(t, ValidateLocalURL(url), url, fakeKey)
	}
}

func TestModelPreferences(t *testing.T) {
	for _, s := range []Settings{
		{}, {Provider: "offline"}, {Provider: "openai"},
		{LocalModel: "llama3.2:3b"}, {Provider: "local", LocalModel: "org/qwen2.5-coder:7b-instruct-q4_K_M"},
	} {
		if err := s.Validate(); err != nil {
			t.Errorf("valid model settings rejected: %v", err)
		}
	}
	requirePrivateError(t, (Settings{Provider: fakeKey}).Validate(), fakeKey)
	requirePrivateError(t, (Settings{Provider: "local"}).Validate())
	requirePrivateError(t, (Settings{LocalURL: "http://example.org:8080/v1"}).Validate(), "example.org")
	for _, model := range []string{
		fakeKey, "org/" + fakeKey, "AKIAEXAMPLE", "ASIAEXAMPLE", "ghp_private", "hf_private",
		"model:tag ", "two words", "a\x00b", "abc\n", "a\tb", "a\u00a0b", "../model", "https://example.org",
	} {
		requirePrivateError(t, (Settings{LocalModel: model}).Validate(), model)
	}
}

func clearModelEnv(t *testing.T) {
	t.Helper()
	mockCredentials(t)
	t.Setenv("OPENDEVOPS_PROVIDER", "")
	t.Setenv("OPENDEVOPS_LOCAL_URL", "")
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "")
}

func TestEffectiveModelDefaults(t *testing.T) {
	clearModelEnv(t)
	for _, tc := range []struct {
		s         Settings
		key, want string
	}{
		{Settings{}, "", "offline"},
		{Settings{KeyStored: true}, "", "openai"},
		{Settings{}, fakeKey, "openai"},
		{Settings{Provider: "offline"}, fakeKey, "offline"},
		{Settings{Provider: "openai"}, "", "openai"},
		{Settings{Provider: "local", LocalModel: "llama3"}, fakeKey, "local"},
	} {
		t.Setenv("OPENAI_API_KEY", tc.key)
		got, err := tc.s.EffectiveModel()
		if err != nil || got.Provider != tc.want || got.LocalURL != "http://127.0.0.1:11434/v1" || got.LocalModel != tc.s.LocalModel {
			t.Errorf("expected %s with default local URL and saved model: %v", tc.want, err)
		}
	}
}

func TestEffectiveModelOverridesStayInMemory(t *testing.T) {
	clearModelEnv(t)
	saved := Settings{Provider: "offline", LocalURL: "http://[::1]:1234/v1", LocalModel: "saved", AWSProfile: "dev"}
	t.Setenv("OPENDEVOPS_PROVIDER", "local")
	got, err := saved.EffectiveModel()
	if err != nil || got.Provider != "local" || got.LocalURL != saved.LocalURL || got.LocalModel != saved.LocalModel {
		t.Fatalf("provider override lost saved local preferences: %v", err)
	}
	t.Setenv("OPENDEVOPS_LOCAL_URL", "http://localhost:8888/v1/")
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "org/model:tag")
	got, err = saved.EffectiveModel()
	if err != nil || got.LocalURL != "http://localhost:8888/v1/" || got.LocalModel != "org/model:tag" || got.AWSProfile != "dev" {
		t.Fatalf("unexpected runtime preferences: %v", err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := saved.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]string
	if json.Unmarshal(data, &fields) != nil || fields["provider"] != "offline" || fields["local_url"] != "http://[::1]:1234/v1" || fields["local_model"] != "saved" {
		t.Fatal("config must persist only the saved preferences")
	}
	if loaded, found, err := Load(path); err != nil || !found || loaded != saved {
		t.Fatalf("saved preferences did not round-trip: %v", err)
	}
}

func TestEffectiveModelRejectsInvalidOverrides(t *testing.T) {
	clearModelEnv(t)
	t.Setenv("OPENDEVOPS_PROVIDER", "local")
	_, err := (Settings{}).EffectiveModel()
	requirePrivateError(t, err)
	for _, name := range []string{"OPENDEVOPS_PROVIDER", "OPENDEVOPS_LOCAL_URL", "OPENDEVOPS_LOCAL_MODEL"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, fakeKey)
			got, err := (Settings{LocalModel: "valid"}).EffectiveModel()
			requirePrivateError(t, err, fakeKey)
			if got != (Settings{}) {
				t.Fatal("returned invalid runtime preferences")
			}
		})
	}
}
