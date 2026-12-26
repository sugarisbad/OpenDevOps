// Package source runs bounded DevOps commands, including guarded scale updates.
package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
)

const limit = 2 << 20

var tooLarge = errors.New("input exceeds 2 MiB; narrow the diff or select a smaller log window")

func Read(path string, stdin io.Reader) (string, error) {
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		stdin = f
	}
	return readLimited(stdin)
}

// ReadSnapshot confines a delegated read to a regular file in a trusted
// operator-selected directory. In particular, never follow a snapshot link.
func ReadSnapshot(dir, name string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("expected a regular snapshot file")
	}
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) {
		return "", errors.New("snapshot changed during open")
	}
	return readLimited(f)
}

func readLimited(stdin io.Reader) (string, error) {
	b, err := io.ReadAll(io.LimitReader(stdin, limit+1))
	if len(b) > limit {
		return "", tooLarge
	}
	return string(b), err
}

type buffer struct {
	data     bytes.Buffer
	overflow bool
}

func (b *buffer) Write(p []byte) (int, error) {
	if b.overflow || len(p) > limit-b.data.Len() {
		b.overflow = true
		// Drain the pipe so the child can exit normally.
		return len(p), nil
	}
	return b.data.Write(p)
}

func run(ctx context.Context, tool string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	path, err := executable(tool)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	var defaults config.Settings
	if tool == "kubectl" || tool == "helm" {
		if path, err := config.Path(); err == nil {
			defaults, _, err = config.Load(path)
			if err != nil {
				return "", err
			}
		}
	}
	cmd.Env = cloudEnv(defaults)
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s: %w", tool, ctx.Err())
	}
	if stdout.overflow || stderr.overflow {
		return "", tooLarge
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w %s", tool, err, strings.TrimSpace(stderr.data.String()))
	}
	return stdout.data.String(), nil
}

// Only the Kubernetes CLIs and their credential plugins receive these defaults.
func cloudEnv(s config.Settings) []string {
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(name) {
		case "OPENDEVOPS_MWS_TOKEN", "OPENDEVOPS_TIMEWEB_TOKEN", "OPENDEVOPS_ALERTMANAGER_TOKEN", "OPENDEVOPS_RUNNER_TOKEN", "OPENDEVOPS_GIGACHAT_ACCESS", "OPENDEVOPS_YC_IAM", "OPENDEVOPS_SELECTEL_IAM", "OPENDEVOPS_GITFLIC_TOKEN", "GH_TOKEN", "OPENAI_API_KEY", "OPENDEVOPS_PROMETHEUS_TOKEN", "OPENDEVOPS_LOKI_TOKEN", "OPENDEVOPS_GRAFANA_TOKEN":
			return true
		}
		return false
	})
	if s.AWSProfile != "" && os.Getenv("AWS_PROFILE") == "" && os.Getenv("AWS_DEFAULT_PROFILE") == "" {
		env = append(env, "AWS_PROFILE="+s.AWSProfile)
	}
	if s.GCPProject != "" && os.Getenv("CLOUDSDK_CORE_PROJECT") == "" {
		env = append(env, "CLOUDSDK_CORE_PROJECT="+s.GCPProject)
	}
	if s.Connections.Kubeconfig != "" && os.Getenv("KUBECONFIG") == "" {
		env = append(env, "KUBECONFIG="+s.Connections.Kubeconfig)
	}
	return env
}

// Login hands interaction directly to the provider's CLI. OpenDevOps never
// parses AWS credentials, OAuth codes or the provider's authentication output.
func Login(ctx context.Context, provider string, s config.Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var args []string
	switch provider {
	case "aws":
		if s.AWSProfile == "" {
			return errors.New("missing AWS profile")
		}
		args = []string{"configure", "sso", "--profile", s.AWSProfile}
	case "gcloud":
		if s.GCPProject == "" {
			return errors.New("missing Google Cloud project")
		}
		args = []string{"auth", "login", "--project=" + s.GCPProject}
	default:
		return errors.New("unknown provider")
	}
	path, err := executable(provider)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
	cmd.Env = cloudEnv(config.Settings{})
	return cmd.Run()
}

func Diff(ctx context.Context, staged bool, base string) (string, error) {
	args := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/"}
	switch {
	case staged:
		args = append(args, "--cached")
	case base != "":
		if strings.HasPrefix(base, "-") || strings.Contains(base, "..") {
			return "", errors.New("base must be a single Git revision")
		}
		args = append(args, base+"...HEAD")
	default:
		args = append(args, "HEAD")
	}
	return run(ctx, "git", append(args, "--")...)
}

var namespacePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func ValidNamespace(name string) bool { return namespacePattern.MatchString(name) }

// Cluster pins kubectl and Helm to the same explicit context and namespace.
func Cluster(ctx context.Context, kind, kubeContext, namespace string) (string, error) {
	if !ValidNamespace(namespace) || kubeContext == "" {
		return "", errors.New("cluster checks require a context and namespace")
	}
	switch kind {
	case "pods":
		return run(ctx, "kubectl", "get", "pods", "--context="+kubeContext, "--namespace="+namespace, "-o", "json")
	case "events":
		return run(ctx, "kubectl", "get", "events", "--field-selector=involvedObject.kind=Pod,type=Warning", "--context="+kubeContext, "--namespace="+namespace, "-o", "json")
	case "releases":
		return run(ctx, "helm", "list", "--deployed", "--failed", "--pending", "--kube-context="+kubeContext, "--namespace="+namespace, "-o", "json")
	default:
		return "", errors.New("unsupported cluster check")
	}
}

func Docker(ctx context.Context, name string) (string, error) {
	var args []string
	if name != "" {
		if err := ValidateDockerContext(name); err != nil {
			return "", err
		}
		args = []string{"--context", name}
	}
	return run(ctx, "docker", append(args, "ps", "--all", "--format", "{{.Names}}\t{{.Status}}")...)
}

func Snapshot(ctx context.Context, tool, namespace string) (string, error) {
	if namespace != "" && !namespacePattern.MatchString(namespace) {
		return "", errors.New("invalid Kubernetes namespace")
	}
	var ns []string
	if namespace != "" {
		ns = []string{"--namespace", namespace}
	}
	switch tool {
	case "docker":
		if namespace != "" {
			return "", errors.New("docker does not take a namespace")
		}
		return Docker(ctx, "")
	case "kubernetes":
		return run(ctx, "kubectl", append([]string{"get", "pods", "--no-headers"}, ns...)...)
	case "helm":
		raw, err := run(ctx, "helm", append([]string{"list", "--failed", "--pending", "--output", "json"}, ns...)...)
		if err != nil {
			return "", err
		}
		return helmStatuses(raw)
	default:
		return "", errors.New("choose --source docker, kubernetes or helm, or supply --file")
	}
}

func helmStatuses(raw string) (string, error) {
	var releases []struct{ Name, Status string }
	if err := json.Unmarshal([]byte(raw), &releases); err != nil {
		return "", fmt.Errorf("invalid helm list output: %w", err)
	}
	var out strings.Builder
	for _, release := range releases {
		fmt.Fprintf(&out, "%s\thelm-status: %s\n", release.Name, release.Status)
	}
	return out.String(), nil
}
