// Package config keeps non-secret preferences separate from the OS credential store.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zalando/go-keyring"
)

const service = "OpenDevOps"
const account = "openai-api-key"

type Settings struct {
	AWSProfile    string      `json:"aws_profile,omitempty"`
	GCPProject    string      `json:"gcp_project,omitempty"`
	KeyStored     bool        `json:"openai_key_stored,omitempty"`
	Provider      string      `json:"provider,omitempty"`
	LocalURL      string      `json:"local_url,omitempty"`
	LocalModel    string      `json:"local_model,omitempty"`
	OpenAIModel   string      `json:"openai_model,omitempty"`
	Connections   Connections `json:"connections,omitzero"`
	SetupComplete bool        `json:"guided_setup,omitempty"`
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "opendevops", "config.json"), nil
}

var profilePattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
var projectPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)

func (s Settings) Validate() error {
	if s.AWSProfile != "" && (!profilePattern.MatchString(s.AWSProfile) || strings.HasPrefix(s.AWSProfile, "sk-") || strings.HasPrefix(s.AWSProfile, "AKIA") || strings.HasPrefix(s.AWSProfile, "ASIA")) {
		return errors.New("expected an AWS profile name, not access keys; use letters, digits, dots, underscores or hyphens")
	}
	if s.GCPProject != "" && (!projectPattern.MatchString(s.GCPProject) || strings.HasPrefix(s.GCPProject, "sk-")) {
		return errors.New("expected a Google Cloud project ID (6–30 lowercase letters, digits or hyphens)")
	}
	if s.OpenAIModel != "" && (!localModelPattern.MatchString(s.OpenAIModel) || len(s.OpenAIModel) > 128 || modelCredential.MatchString(s.OpenAIModel) || strings.Contains(s.OpenAIModel, "/")) {
		return errors.New("expected an OpenAI model ID, not a key or URL")
	}
	return s.validateModel()
}

func Load(path string) (Settings, bool, error) {
	var s Settings
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	if json.Unmarshal(data, &s) != nil || strings.TrimSpace(string(data)) == "null" {
		return Settings{}, false, errors.New("invalid OpenDevOps config.json")
	}
	return s, true, s.Validate()
}

func (s Settings) Save(path string) error {
	if err := s.Validate(); err != nil {
		return err
	}
	return saveJSON(path, s)
}

func saveJSON(path string, value any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(append(data, '\n'))
	if err := tmp.Close(); err != nil {
		return err
	}
	if writeErr != nil {
		return writeErr
	}
	return os.Rename(tmp.Name(), path)
}

// OpenAIKey is called only by commands that require an API request.
func (s Settings) OpenAIKey() (string, error) {
	if key := os.Getenv("OPENAI_API_KEY"); key != "" {
		return key, nil
	}
	if !s.KeyStored {
		return "", errors.New("run opendevops setup or set OPENAI_API_KEY")
	}
	key, err := keyring.Get(service, account)
	if err != nil || key == "" {
		return "", errors.New("cannot read the saved OpenAI key; unlock the OS credential store, run opendevops setup or set OPENAI_API_KEY")
	}
	return key, nil
}

func (s *Settings) StoreKey(key string) error {
	if !strings.HasPrefix(key, "sk-") || len(key) < 16 || strings.ContainsAny(key, " \r\n\t") {
		return errors.New("invalid key format; expected a single OpenAI API key beginning with sk-")
	}
	if err := keyring.Set(service, account, key); err != nil {
		return errors.New("cannot save the key in the OS credential store; unlock it or set OPENAI_API_KEY instead")
	}
	s.KeyStored = true
	return nil
}

func (s *Settings) RemoveKey() error {
	if err := keyring.Delete(service, account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errors.New("cannot remove the OpenAI key from the OS credential store")
	}
	s.KeyStored = false
	return nil
}
