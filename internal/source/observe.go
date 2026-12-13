package source

import (
	"context"
	"errors"
	"regexp"
)

// ObserveSpec describes a namespace-local, single instance monitoring stack.
// Only names of existing credentials are accepted.
type ObserveSpec struct {
	Kubeconfig     string `json:"-"`
	Context        string `json:"context"`
	Namespace      string `json:"namespace"`
	Name           string `json:"name"`
	AdminSecret    string `json:"admin_secret"`
	SlackSecret    string `json:"slack_secret,omitempty"`
	TelegramSecret string `json:"telegram_secret,omitempty"`
	TelegramChatID int64  `json:"telegram_chat_id,omitempty"`
}

func (s ObserveSpec) target() PlatformSpec {
	return PlatformSpec{Kubeconfig: s.Kubeconfig, Context: s.Context, Namespace: s.Namespace, Name: s.Name}
}

func (s ObserveSpec) Validate() error {
	if err := s.target().validateContext(); err != nil {
		return err
	}
	if err := s.target().validateName(); err != nil {
		return err
	}
	if !platformDNS(s.AdminSecret) || s.SlackSecret != "" && (!platformDNS(s.SlackSecret) || s.SlackSecret == s.AdminSecret) ||
		s.TelegramSecret != "" && (!platformDNS(s.TelegramSecret) || s.TelegramSecret == s.AdminSecret || s.TelegramSecret == s.SlackSecret) {
		return errors.New("provide distinct existing Secret names for Grafana and each enabled receiver")
	}
	if (s.TelegramSecret == "") != (s.TelegramChatID == 0) || s.TelegramChatID < -4503599627370495 || s.TelegramChatID > 4503599627370495 {
		return errors.New("Telegram requires both a Secret name and a nonzero signed chat ID of at most 52 bits")
	}
	return nil
}

func (s ObserveSpec) Objects() ([]PlatformObject, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return append([]PlatformObject{observeConfig(s)}, observeWorkloads(s)...), nil
}

func OpenObserve(ctx context.Context, s ObserveSpec) (*PlatformClient, error) {
	objects, err := s.Objects()
	if err != nil {
		return nil, err
	}
	return openPlatformClient(ctx, s.target(), objects)
}

type OpsSpec struct {
	Kubeconfig      string `json:"-"`
	Context         string `json:"context"`
	Node            string `json:"node,omitempty"`
	TargetVersion   string `json:"target_version,omitempty"`
	NodeHourlyCents int    `json:"node_hourly_cents,omitempty"`
	ExpectWorkers   int    `json:"expect_workers,omitempty"`
	ExpectVersion   string `json:"expect_version,omitempty"`
}

var opsVersion = regexp.MustCompile(`^1\.[1-9][0-9]$`)

func (s OpsSpec) Validate() error {
	if err := (PlatformSpec{Kubeconfig: s.Kubeconfig, Context: s.Context}).validateContext(); err != nil {
		return err
	}
	if s.Node != "" && !platformDNS(s.Node) || s.TargetVersion != "" && !opsVersion.MatchString(s.TargetVersion) ||
		s.NodeHourlyCents < 0 || s.NodeHourlyCents > 1000000 {
		return errors.New("expected a node DNS name, Kubernetes minor 1.NN and 0–1000000 USD cents per node-hour")
	}
	if s.ExpectWorkers != 0 || s.ExpectVersion != "" {
		if s.ExpectWorkers < 1 || s.ExpectWorkers > 12 || (!managedVersion.MatchString(s.ExpectVersion) && !k3sVersion.MatchString(s.ExpectVersion)) {
			return errors.New("cluster verification requires 1–12 expected workers and a managed minor or exact K3s release")
		}
	}
	return nil
}
