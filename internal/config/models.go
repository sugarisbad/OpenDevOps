package config

import (
	"cmp"
	"errors"
	"os"
	"regexp"
	"strconv"
)

const DefaultLocalURL = "http://127.0.0.1:11434/v1"

var localURLPattern = regexp.MustCompile(`^http://(?:127\.0\.0\.1|localhost|\[::1\]):([0-9]+)/v1/?$`)
var localModelPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*(?:[/:][a-zA-Z0-9_][a-zA-Z0-9_.-]*)*$`)
var modelCredential = regexp.MustCompile(`(?i)(?:^|[/:._-])(?:sk-|AKIA|ASIA|gh[pousr]_|github_pat_|glpat-|hf_|AIza|xox[baprs]-|bearer:|password:|token:|api[-_]?key:)`)

// ValidateLocalURL checks the literal URL before any decoding or normalization.
func ValidateLocalURL(baseURL string) error {
	if match := localURLPattern.FindStringSubmatch(baseURL); match != nil {
		if port, err := strconv.ParseUint(match[1], 10, 16); err == nil && port > 0 {
			return nil
		}
	}
	return errors.New("expected a local HTTP URL with host 127.0.0.1, localhost or [::1], port 1–65535 and path /v1")
}

func (s Settings) validateModel() error {
	switch s.Provider {
	case "", "offline", "local", "openai":
	default:
		return errors.New("expected provider offline, local or openai")
	}
	if s.LocalURL != "" {
		if err := ValidateLocalURL(s.LocalURL); err != nil {
			return err
		}
	}
	if s.Provider == "local" && s.LocalModel == "" {
		return errors.New("local provider requires a model ID; run opendevops setup or set OPENDEVOPS_LOCAL_MODEL")
	}
	if s.LocalModel != "" && (len(s.LocalModel) > 512 || !localModelPattern.MatchString(s.LocalModel) || modelCredential.MatchString(s.LocalModel)) {
		return errors.New("expected a local model ID, not credentials; use letters, digits, dots, underscores, hyphens, slashes or colons")
	}
	return nil
}

// EffectiveModel returns a runtime copy. Save the original settings to keep
// environment overrides and inferred defaults out of config.json.
func (s Settings) EffectiveModel() (Settings, error) {
	fallback := "offline"
	if s.KeyStored || os.Getenv("OPENAI_API_KEY") != "" {
		fallback = "openai"
	}
	return s.model(cmp.Or(os.Getenv("OPENDEVOPS_PROVIDER"), s.Provider, fallback))
}

// An existing key alone is not consent to send new chat messages to OpenAI.
func (s Settings) ChatModel(override string) (Settings, error) {
	return s.model(cmp.Or(override, os.Getenv("OPENDEVOPS_PROVIDER"), s.Provider, "offline"))
}

func (s Settings) model(provider string) (Settings, error) {
	s.Provider = provider
	s.LocalURL = cmp.Or(os.Getenv("OPENDEVOPS_LOCAL_URL"), s.LocalURL, DefaultLocalURL)
	s.LocalModel = cmp.Or(os.Getenv("OPENDEVOPS_LOCAL_MODEL"), s.LocalModel)
	if err := s.Validate(); err != nil {
		return Settings{}, err
	}
	return s, nil
}
