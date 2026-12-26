package source

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"time"
)

type historyRunner func(context.Context, ...string) ([]byte, error)

func helmHistoryCommand(ctx context.Context, args ...string) ([]byte, error) {
	tool, err := executable("helm")
	if err != nil || !filepath.IsAbs(tool) {
		return nil, badService
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tool, args...)
	dir := filepath.Dir(args[3])
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "USERPROFILE=" + dir, "HELM_PLUGINS=" + filepath.Join(dir, "none"), "HELM_CONFIG_HOME=" + dir, "HELM_CACHE_HOME=" + dir, "HELM_DATA_HOME=" + dir}
	cmd.WaitDelay = time.Second
	var b buffer
	cmd.Stdout = &b
	if cmd.Run() != nil || b.overflow {
		return nil, badService
	}
	return b.data.Bytes(), nil
}

func collectHistory(ctx context.Context, s *ServiceSample, release, kube string, run historyRunner) error {
	if len(release) > 53 || !ValidNamespace(release) || s.Pod.Metadata.Labels["app.kubernetes.io/instance"] != release {
		return badService
	}
	data, err := run(ctx, "history", release, "--kubeconfig", kube, "--kube-context", s.Cluster, "--namespace", s.Namespace, "--max", "32", "--output", "json")
	if err != nil || len(data) > 256*1024 {
		return badService
	}
	candidate := *s
	candidate.History = nil
	candidate.Release = release
	if json.Unmarshal(data, &candidate.History) != nil || len(candidate.History) == 0 {
		return badService
	}
	r, err := candidate.report()
	if err != nil {
		return badService
	}
	s.Release = release
	s.History = r.History
	return nil
}
