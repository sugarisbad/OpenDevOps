package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sugarisbad/OpenDevOps/v2/internal/advisor"
)

func TestChatDeliveryLocalFields(t *testing.T) {
	s := deliveryTarget(t)
	answers := []string{s.Repo, s.Output, "main", "https://gitlab.com/org/repo.git", s.Name, s.Namespace, s.Image,
		"8080", "2", "gitlab", "helm", "flux", "no", ""}
	checkDeliveryDialog(t, []string{"Set up CI/CD for untrusted-target", "Настрой CI/CD", "/do delivery"}, answers,
		[]string{"Каталог локального репозитория", s.Repo, s.Output, "staging/checkout", s.Image, "CI: gitlab", "helm", "flux"})
}

func TestChatRolloutLocalFields(t *testing.T) {
	s := rolloutTarget(t)
	answers := []string{s.Kubeconfig, s.Context, s.Namespace, s.Name, s.Container, s.From, s.To, "no", ""}
	checkDeliveryDialog(t, []string{"Update deployment image in untrusted-target", "Обнови образ приложения", "/do rollout"}, answers,
		[]string{"Имя контейнера", s.Kubeconfig, `Context "lab"`, "Deployment staging/checkout", "container server", s.From, s.To, "откат"})
}

func checkDeliveryDialog(t *testing.T, requests, answers, fields []string) {
	t.Helper()
	for _, request := range requests {
		var out, prompts strings.Builder
		c := chat{reader: bufio.NewReader(strings.NewReader(strings.Join(answers, "\n"))), out: &out, prompts: &prompts}
		c.complete = func(context.Context, string, string) (*advisor.Advice, error) {
			t.Fatal("sent a local workflow to the model")
			return nil, nil
		}
		err := c.turn(t.Context(), request)
		preview, _, offered := strings.Cut(prompts.String(), "Type yes")
		if err == nil || out.Len() != 0 || !offered || strings.Contains(preview, "untrusted-target") || strings.Contains(prompts.String(), "Type approve") {
			t.Fatal(request, err, out.String(), prompts.String())
		}
		for _, field := range append(fields, "Введите yes") {
			if !strings.Contains(preview, field) {
				t.Fatalf("missing %q: %s", field, preview)
			}
		}
	}
}

func TestChatDeliveryBoundaries(t *testing.T) {
	isolatedConfig(t)
	for _, request := range []string{"Настрой CI/CD", "Update deployment image"} {
		for _, flag := range []string{"--snapshots", "--cloud-snapshots", "--linux-snapshots"} {
			_, prompts := compatRun(t, []string{"chat", "--provider", "offline", flag, "missing", request}, "yes\n", 2)
			if !strings.Contains(prompts, "changes are disabled") || strings.Contains(prompts, "Local workflow") {
				t.Fatal(prompts)
			}
		}
		c := chat{reader: bufio.NewReader(strings.NewReader(strings.Repeat("x", 20<<10) + "\nyes\n")), out: io.Discard, prompts: io.Discard}
		if err := c.turn(t.Context(), request); !errors.Is(err, bufio.ErrBufferFull) || !c.stopInput {
			t.Fatal("oversized answer not rejected", err)
		}
	}
}
