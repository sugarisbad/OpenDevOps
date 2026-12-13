package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

const fakeKey = "sk-test-only-credential"

// The keyring provider and environment are process-wide; keep these tests serial.
func mockCredentials(t *testing.T) {
	t.Helper()
	t.Setenv("OPENAI_API_KEY", "")
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
}

func requirePrivateError(t *testing.T, err error, hidden ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, value := range hidden {
		if strings.Contains(err.Error(), value) {
			t.Fatal("error disclosed private input")
		}
	}
}

func TestFirstRunAndSavedPreferences(t *testing.T) {
	mockCredentials(t)
	dir := filepath.Join(t.TempDir(), "opendevops")
	path := filepath.Join(dir, "config.json")
	if got, found, err := Load(path); err != nil || found || got != (Settings{}) {
		t.Fatalf("missing config: found=%v err=%v, expected empty settings", found, err)
	}

	s := Settings{AWSProfile: "dev.team_1", GCPProject: "dev-01"}
	if err := s.StoreKey(fakeKey); err != nil || !s.KeyStored {
		t.Fatalf("store key: stored=%v err=%v", s.KeyStored, err)
	}
	const override = "sk-environment-only"
	t.Setenv("OPENAI_API_KEY", override)
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		for name, want := range map[string]os.FileMode{dir: 0700, path: 0600} {
			info, err := os.Stat(name)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != want {
				t.Errorf("%s permissions: got %o, want %o", name, got, want)
			}
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 3 || fields["aws_profile"] != s.AWSProfile || fields["gcp_project"] != s.GCPProject ||
		fields["openai_key_stored"] != true || strings.Contains(string(data), fakeKey) || strings.Contains(string(data), override) {
		t.Fatal("config must contain only preferences and the saved-key flag")
	}
	got, found, err := Load(path)
	if err != nil || !found || got != s {
		t.Fatalf("saved preferences did not round-trip: found=%v err=%v", found, err)
	}
	if key, err := got.OpenAIKey(); err != nil || key != override {
		t.Fatal("environment key did not override the stored key")
	}
	t.Setenv("OPENAI_API_KEY", "")
	if key, err := got.OpenAIKey(); err != nil || key != fakeKey {
		t.Fatal("expected fallback to the original keyring entry")
	}
	if key, err := (Settings{}).OpenAIKey(); err == nil || key != "" {
		t.Fatal("unconfigured settings used a keyring entry")
	}
	if err := got.RemoveKey(); err != nil || got.KeyStored {
		t.Fatalf("remove key: stored=%v err=%v", got.KeyStored, err)
	}
	if key, err := s.OpenAIKey(); err == nil || key != "" {
		t.Fatal("stale settings could still retrieve a removed key")
	}
	if err := s.RemoveKey(); err != nil || s.KeyStored {
		t.Fatal("removing a missing key should clear the stale flag")
	}
	if err := got.Save(path); err != nil {
		t.Fatal(err)
	}
	if updated, found, err := Load(path); err != nil || !found || updated != got {
		t.Fatal("replacing config did not persist key removal")
	}
}

func TestInvalidKeysDoNotReplaceSavedKey(t *testing.T) {
	mockCredentials(t)
	var s Settings
	if err := s.StoreKey(fakeKey); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"", "sk-too-short", "wrong-prefix-test-key", fakeKey + " x", fakeKey + "\n", fakeKey + "\r", fakeKey + "\t"} {
		err := s.StoreKey(input)
		if err == nil || (input != "" && strings.Contains(err.Error(), input)) {
			t.Fatal("invalid key was accepted or disclosed")
		}
		if key, err := s.OpenAIKey(); err != nil || key != fakeKey {
			t.Fatal("invalid key changed the saved credential")
		}
	}
}

func TestKeyringFailures(t *testing.T) {
	mockCredentials(t)
	const detail = "private-provider-detail"
	keyring.MockInitWithError(errors.New(detail))
	var s Settings
	requirePrivateError(t, s.StoreKey(fakeKey), fakeKey, detail)
	if s.KeyStored {
		t.Fatal("failed write marked key as stored")
	}
	s.KeyStored = true
	key, err := s.OpenAIKey()
	requirePrivateError(t, err, detail)
	if key != "" {
		t.Fatal("failed read returned a key")
	}
	requirePrivateError(t, s.RemoveKey(), detail)
	if !s.KeyStored {
		t.Fatal("failed removal cleared saved-key flag")
	}
	t.Setenv("OPENAI_API_KEY", fakeKey)
	if key, err := (Settings{}).OpenAIKey(); err != nil || key != fakeKey {
		t.Fatal("environment-only setup should work with an unavailable keyring")
	}
}

func TestValidatePreferences(t *testing.T) {
	mockCredentials(t)
	for _, s := range []Settings{
		{},
		{AWSProfile: "_team.prod-1", GCPProject: "a12345"},
		{AWSProfile: strings.Repeat("x", 128), GCPProject: strings.Repeat("a", 30)},
	} {
		if err := s.Validate(); err != nil {
			t.Errorf("valid preferences rejected: %v", err)
		}
	}
	for _, profile := range []string{fakeKey, "AKIAEXAMPLE", "ASIAEXAMPLE", "-flag", "../dev", "two words", strings.Repeat("x", 129)} {
		requirePrivateError(t, (Settings{AWSProfile: profile}).Validate(), profile)
	}
	for _, project := range []string{fakeKey, "short", "9project", "Project", "project-", "project_id", strings.Repeat("a", 31)} {
		requirePrivateError(t, (Settings{GCPProject: project}).Validate(), project)
	}
}

func TestInvalidConfig(t *testing.T) {
	mockCredentials(t)
	path := filepath.Join(t.TempDir(), "config.json")
	valid := Settings{AWSProfile: "dev"}
	if err := valid.Save(path); err != nil {
		t.Fatal(err)
	}
	requirePrivateError(t, (Settings{AWSProfile: fakeKey}).Save(path), fakeKey)
	if got, found, err := Load(path); err != nil || !found || got != valid {
		t.Fatal("invalid save damaged the existing config")
	}
	for _, input := range []string{
		`null`,
		`{"aws_profile":"` + fakeKey + `"`,
		`{"openai_key_stored":"` + fakeKey + `"}`,
		`{"aws_profile":"` + fakeKey + `"}`,
		`{"gcp_project":"private/invalid"}`,
	} {
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		_, _, err := Load(path)
		requirePrivateError(t, err, fakeKey, "private/invalid")
	}
}

func TestConfigFileFailures(t *testing.T) {
	mockCredentials(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(path); err == nil {
		t.Fatal("reading a directory should fail")
	}
	var s Settings
	if err := s.Save(path); err == nil {
		t.Fatal("replacing a directory should fail")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("failed save should leave only the original directory: %v", err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(filepath.Join(file, "config.json")); err == nil {
		t.Fatal("saving under a regular file should fail")
	}
}
