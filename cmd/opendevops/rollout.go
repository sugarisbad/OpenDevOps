package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/change"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const rolloutUsage = `Usage: opendevops rollout --kubeconfig ABS --context NAME --namespace NS --name NAME
  --container NAME --from IMAGE_DIGEST --to IMAGE_DIGEST [--run] [--json]

Use fully qualified images such as registry.example.org/path@sha256:HEX.
Offline preview by default. With --run, type yes to read the live Deployment,
then approve PLAN_ID to replace and verify the image. Rollback requires the
same Deployment generation and spec as the replacement.`

func runRollout(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	d := newRollout()
	fs := flag.NewFlagSet(d.name, flag.ContinueOnError)
	s := &d.spec
	fs.StringVar(&s.Kubeconfig, "kubeconfig", "", "absolute local kubeconfig file path")
	fs.StringVar(&s.Context, "context", "", "explicit Kubernetes context")
	fs.StringVar(&s.Namespace, "namespace", "", "Deployment namespace")
	fs.StringVar(&s.Name, "name", "", "Deployment name")
	fs.StringVar(&s.Container, "container", "", "container name in the Deployment")
	fs.StringVar(&s.From, "from", "", "expected current image pinned by SHA-256")
	fs.StringVar(&s.To, "to", "", "replacement image pinned by SHA-256")
	return d.cli(ctx, fs, rolloutUsage, args, in, out, stderr)
}

func newRollout() deliveryCommand[source.RolloutSpec] {
	return deliveryCommand[source.RolloutSpec]{name: "rollout", describe: describeRollout, apply: change.Rollout}
}

func describeRollout(s source.RolloutSpec, dialog bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Offline preview | Kubernetes rollout\nKubeconfig: %s\nContext %q | Deployment %s/%s | container %s\nFrom: %s\nTo: %s\n",
		s.Kubeconfig, s.Context, s.Namespace, s.Name, s.Container, s.From, s.To)
	fmt.Fprintln(&b, "Read the live Deployment, then replace the expected image and verify the rollout.")
	fmt.Fprintln(&b, "On failure, attempt rollback only if the Deployment still has the replacement generation and spec.")
	if dialog {
		fmt.Fprintln(&b, "Введите yes для чтения Deployment. Замена образа требует отдельного подтверждения. При сбое откат возможен только при неизменных generation и spec после замены.")
	}
	return b.String()
}
