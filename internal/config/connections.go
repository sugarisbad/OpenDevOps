package config

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/zalando/go-keyring"
)

// Connections contains user-selected defaults, never credential values.
type Connections struct {
	Context    string   `json:"context,omitempty"`
	Namespace  string   `json:"namespace,omitempty"`
	Kubeconfig string   `json:"kubeconfig,omitempty"`
	Docker     string   `json:"docker_context,omitempty"`
	SSH        SSH      `json:"ssh,omitzero"`
	AWS        Scope    `json:"aws,omitzero"`
	GCP        Scope    `json:"gcp,omitzero"`
	Azure      Scope    `json:"azure,omitzero"`
	Yandex     Scope    `json:"yandex,omitzero"`
	Selectel   Scope    `json:"selectel,omitzero"`
	VK         Scope    `json:"vk,omitzero"`
	Prometheus Endpoint `json:"prometheus,omitzero"`
	Loki       Endpoint `json:"loki,omitzero"`
	Grafana    Endpoint `json:"grafana,omitzero"`
	GitHub     Endpoint `json:"github,omitzero"`
}

type Scope struct {
	Account  string `json:"account"`
	Location string `json:"location"`
}

type SSH struct {
	Host       string `json:"host"`
	User       string `json:"user"`
	KnownHosts string `json:"known_hosts"`
	Identity   string `json:"identity"`
	Service    string `json:"service,omitempty"`
	Port       int    `json:"port"`
}

type Endpoint struct {
	Origin string `json:"origin"`
	Stored bool   `json:"token_stored,omitempty"`
}

func (c *Connections) Endpoint(kind string) *Endpoint {
	switch kind {
	case "prometheus":
		return &c.Prometheus
	case "loki":
		return &c.Loki
	case "grafana":
		return &c.Grafana
	case "github":
		return &c.GitHub
	}
	return nil
}

func TokenEnv(kind string) string {
	switch kind {
	case "github":
		return "GH_TOKEN"
	case "prometheus", "loki", "grafana":
		return "OPENDEVOPS_" + strings.ToUpper(kind) + "_TOKEN"
	}
	return ""
}

// Bind keyring entries to both the service and its exact origin. Editing
// config.json or passing another URL must not redirect a stored bearer token.
func (e Endpoint) account(kind string) string {
	return fmt.Sprintf("%s-%x", kind, sha256.Sum256([]byte(strings.TrimSuffix(e.Origin, "/"))))
}

func (e *Endpoint) Store(kind, token string) error {
	if TokenEnv(kind) == "" || e.Origin == "" || len(token) == 0 || len(token) > 8192 || strings.IndexFunc(token, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
		return errors.New("expected a single bearer token without spaces")
	}
	if err := keyring.Set(service, e.account(kind), token); err != nil {
		return errors.New("cannot save token; unlock the OS credential store or use the service environment variable")
	}
	e.Stored = true
	return nil
}

func (e Endpoint) Remove(kind string) error {
	if !e.Stored {
		return nil
	}
	if err := keyring.Delete(service, e.account(kind)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errors.New("cannot remove token; unlock the OS credential store")
	}
	return nil
}

// Called only for a live HTTP operation, never by previews or status display.
func ServiceToken(kind, origin string) (string, error) {
	env := TokenEnv(kind)
	if env == "" {
		return "", errors.New("unsupported service")
	}
	if value := os.Getenv(env); value != "" {
		return value, nil
	}
	path, err := Path()
	if err != nil {
		return "", nil
	}
	cfg, _, err := Load(path)
	if err != nil {
		return "", err
	}
	e := cfg.Connections.Endpoint(kind)
	if !e.Stored || strings.TrimSuffix(e.Origin, "/") != strings.TrimSuffix(origin, "/") {
		return "", nil
	}
	token, err := keyring.Get(service, e.account(kind))
	if err != nil || token == "" {
		return "", errors.New("cannot read stored token; unlock the OS credential store or run opendevops setup --connections")
	}
	return token, nil
}
