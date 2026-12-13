package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const observeUsage = `Usage: opendevops observe --kubeconfig ABS --context NAME --namespace NS --name NAME
  --admin-secret NAME [--slack-secret NAME] [--telegram-secret NAME --telegram-chat-id ID]
  [--run] [--json]

Preview an ephemeral monitoring stack offline. Supply existing Secret names,
never values. Enabled receivers can send alerts outside the cluster.
With --run, type yes for live reads, then approve PLAN_ID to authorize writes.`

type observeOptions struct {
	spec              source.ObserveSpec
	run, json, dialog bool
}

func (o *observeOptions) chatID(value string) error {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id == 0 {
		return errors.New("expected a nonzero signed decimal Telegram chat ID")
	}
	o.spec.TelegramChatID = id
	return nil
}

func runObserve(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	var o observeOptions
	fs := flag.NewFlagSet("observe", flag.ContinueOnError)
	s := &o.spec
	fs.StringVar(&s.Kubeconfig, "kubeconfig", "", "absolute local kubeconfig file path")
	fs.StringVar(&s.Context, "context", "", "explicit Kubernetes context")
	fs.StringVar(&s.Namespace, "namespace", "", "existing monitoring namespace")
	fs.StringVar(&s.Name, "name", "", "monitoring stack name (1–24 lowercase letters, digits and hyphens)")
	fs.StringVar(&s.AdminSecret, "admin-secret", "", "existing Grafana admin Secret name (key: password)")
	fs.StringVar(&s.SlackSecret, "slack-secret", "", "existing Slack webhook Secret name (key: webhook-url)")
	fs.StringVar(&s.TelegramSecret, "telegram-secret", "", "existing Telegram bot Secret name (key: bot-token)")
	fs.Func("telegram-chat-id", "signed decimal chat ID for Telegram notifications", o.chatID)
	fs.BoolVar(&o.run, "run", false, "prompt before live reads and again before changes")
	fs.BoolVar(&o.json, "json", false, "write the JSON report and manifests to stdout")
	return runKubeCLI(fs, observeUsage, args, in, out, stderr, func(c *chat) error {
		return o.execute(ctx, c, change.Observe)
	})
}

func runKubeCLI(fs *flag.FlagSet, usage string, args []string, in io.Reader, out, stderr io.Writer, execute func(*chat) error) int {
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "opendevops: unexpected positional argument; see %s --help\n", fs.Name())
		return 2
	}
	c := chat{reader: bufio.NewReader(in), out: out, prompts: stderr}
	if err := execute(&c); err != nil {
		fmt.Fprintln(stderr, "opendevops:", printable(err.Error()))
		return 2
	}
	return 0
}

type observeReport struct {
	Command string                  `json:"command"`
	Spec    source.ObserveSpec      `json:"spec"`
	Objects []source.PlatformObject `json:"objects"`
	change.PlatformResult
}

func (r observeReport) description() string {
	var b strings.Builder
	s := r.Spec
	fmt.Fprintf(&b, "Offline preview | Kubernetes monitoring | create or resume\nKubeconfig: %s\nContext %q | namespace %s | stack %s\n",
		s.Kubeconfig, s.Context, s.Namespace, s.Name)
	fmt.Fprintln(&b, "Review 1 ConfigMap, 4 internal ClusterIP Services and 4 single-replica Deployments:")
	for i, obj := range r.Objects {
		meta := obj["metadata"].(source.PlatformObject)
		fmt.Fprintf(&b, "  %d. %s/%s\n", i+1, obj["kind"], meta["name"])
		if obj["kind"] == "Deployment" {
			template := obj["spec"].(source.PlatformObject)["template"].(source.PlatformObject)
			for _, container := range template["spec"].(source.PlatformObject)["containers"].([]source.PlatformObject) {
				fmt.Fprintln(&b, "     Image:", container["image"])
				req := container["resources"].(source.PlatformObject)["requests"].(map[string]string)
				fmt.Fprintf(&b, "     Requests: %s CPU, %s memory, %s ephemeral storage\n", req["cpu"], req["memory"], req["ephemeral-storage"])
			}
		}
	}
	fmt.Fprintln(&b, "Prometheus scrapes the stack and alerts through Alertmanager. Grafana includes a dashboard and Prometheus and Loki data sources.")
	fmt.Fprintln(&b, "Storage is ephemeral: replacing pods can erase metrics, logs and local changes.")
	fmt.Fprintln(&b, "Existing Grafana admin Secret:", s.AdminSecret, "(key: password)")
	if s.SlackSecret != "" {
		fmt.Fprintln(&b, "Slack webhook Secret:", s.SlackSecret, "(key: webhook-url)")
	}
	if s.TelegramSecret != "" {
		fmt.Fprintf(&b, "Telegram bot Secret: %s (key: bot-token) | chat ID: %d\n", s.TelegramSecret, s.TelegramChatID)
	}
	if s.SlackSecret != "" || s.TelegramSecret != "" {
		fmt.Fprintln(&b, "Alertmanager may send external notifications with alert details and target names to the enabled receivers.")
	} else {
		fmt.Fprintln(&b, "External notifications are disabled.")
	}
	fmt.Fprintln(&b, "Cost: CPU, memory and ephemeral storage may require additional nodes. Network charges may apply. Created resources remain on failure.")
	return b.String()
}

type observeFunc func(context.Context, source.ObserveSpec, func(context.Context, string) string, func(string)) (change.PlatformResult, error)

func (o observeOptions) execute(ctx context.Context, c *chat, apply observeFunc) error {
	objects, err := o.spec.Objects()
	if err != nil {
		return err
	}
	r := observeReport{Command: "observe", Spec: o.spec, Objects: objects, PlatformResult: change.PlatformResult{Status: "preview"}}
	if o.run {
		prompt := r.description()
		if o.dialog {
			prompt += "Хранилище временное. Подключённые каналы могут получать внешние уведомления. Введите yes для проверки кластера. Изменения требуют отдельного подтверждения.\n"
		}
		if err := c.confirm(ctx, prompt+"Read live Kubernetes state before separate write approval?"); err != nil {
			return err
		}
		review := operationReview{c: c, dialog: o.dialog}
		r.PlatformResult, err = apply(ctx, o.spec, review.confirm, review.progress)
		err = errors.Join(err, review.err)
	}
	if o.json {
		return errors.Join(err, json.NewEncoder(c.out).Encode(r))
	}
	if !o.run {
		_, err := fmt.Fprintln(c.out, r.description()+"Add --run to review live state and approve changes.")
		return err
	}
	var result strings.Builder
	fmt.Fprintf(&result, "OpenDevOps observe | %s | completed: %d\n", r.Status, r.Completed)
	if r.PlanID != "" {
		fmt.Fprintln(&result, "Plan ID:", r.PlanID)
	}
	_, writeErr := io.WriteString(c.out, result.String())
	return errors.Join(err, writeErr)
}
