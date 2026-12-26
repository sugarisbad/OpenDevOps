package source

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ProjectInventory defaults to allowlisted labels. The opt-in local graph can include names but carries
// neither repository paths nor inferred permissions or execution targets.
type ProjectInventory struct {
	Graph        *ProjectGraph  `json:"graph,omitempty"`
	Schema       int            `json:"schema"`
	Signals      map[string]int `json:"signals"`
	Environments map[string]int `json:"environment_hints"`
	Incomplete   bool           `json:"incomplete"`
}

func projectSignal(dir, base string) string {
	yml := strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".yml")
	switch base {
	case "dockerfile", "containerfile":
		return "container"
	case "compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml":
		return "compose"
	case "chart.yaml":
		return "helm"
	case "kustomization.yaml", "kustomization.yml":
		return "kustomize"
	case "ansible.cfg", "playbook.yml", "playbook.yaml":
		return "ansible"
	case ".gitlab-ci.yml":
		return "gitlab-ci"
	case ".gitflic-ci.yaml", ".gitflic-ci.yml":
		return "gitflic-ci"
	case "jenkinsfile":
		return "jenkins"
	case "go.mod":
		return "go"
	case "package.json":
		return "node"
	case "pyproject.toml":
		return "python"
	}
	if strings.HasSuffix(base, ".tf") || strings.HasSuffix(base, ".tf.json") {
		return "terraform"
	}
	if strings.HasSuffix(base, ".tofu") || strings.HasSuffix(base, ".tofu.json") {
		return "opentofu"
	}
	if yml {
		switch filepath.ToSlash(dir) {
		case ".github/workflows":
			return "github-actions"
		case ".gitverse/workflows":
			return "gitverse-actions"
		}
		switch base {
		case "deployment.yaml", "deployment.yml", "service.yaml", "service.yml", "ingress.yaml", "ingress.yml":
			return "kubernetes"
		}
	}
	return ""
}

// ScanProject only enumerates directory metadata. No file content, config,
// VCS commands, plugins, hooks, manifests or subprocesses are loaded.
func ScanProject(ctx context.Context, path string) (ProjectInventory, error) {
	return scanProject(ctx, path, nil)
}
func scanProject(ctx context.Context, path string, g *graphBuilder) (ProjectInventory, error) {
	r := ProjectInventory{Schema: 1, Signals: map[string]int{}, Environments: map[string]int{}}
	invalid := errors.New("expected a readable Git project root without symlinks")
	info, e := os.Lstat(path)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return r, invalid
	}
	root, e := os.OpenRoot(path)
	if e != nil {
		return r, invalid
	}
	defer root.Close()
	dot, e := root.Lstat(".git")
	if e != nil || (!dot.IsDir() && !dot.Mode().IsRegular()) || dot.Mode()&os.ModeSymlink != 0 {
		return r, invalid
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	remaining := 10000
	var walk func(string, int) error
	walk = func(dir string, depth int) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if depth > 12 || remaining <= 0 {
			r.Incomplete = true
			return nil
		}
		if depth > 0 {
			if _, err := root.Lstat(filepath.Join(dir, ".git")); !errors.Is(err, os.ErrNotExist) {
				return nil
			}
		}
		d, e := root.Open(dir)
		if e != nil {
			r.Incomplete = true
			return nil
		}
		defer d.Close()
		for {
			if e := ctx.Err(); e != nil {
				return e
			}
			entries, err := d.ReadDir(64)
			for _, entry := range entries {
				if remaining <= 0 {
					r.Incomplete = true
					return nil
				}
				remaining--
				name := entry.Name()
				base := strings.ToLower(name)
				if !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:/") {
					continue
				}
				if strings.HasPrefix(base, ".") && base != ".github" && base != ".gitverse" && base != ".gitlab-ci.yml" && base != ".gitflic-ci.yaml" && base != ".gitflic-ci.yml" {
					continue
				}
				switch base {
				case "vendor", "node_modules", "dist", "out", "target", "build", "bin", "coverage", "secrets", "credentials", "private", "fixtures", "testdata", "__pycache__":
					continue
				}
				child := filepath.Join(dir, name)
				meta, e := root.Lstat(child)
				if e != nil {
					r.Incomplete = true
					continue
				}
				if meta.Mode()&os.ModeSymlink != 0 {
					continue
				}
				if meta.IsDir() {
					if e := walk(child, depth+1); e != nil {
						return e
					}
					continue
				}
				if !meta.Mode().IsRegular() {
					continue
				}
				kind := projectSignal(strings.ToLower(dir), base)
				if kind == "" {
					continue
				}
				if g != nil {
					g.read(root, child, kind, meta)
				}
				r.Signals[kind]++
				for _, part := range strings.Split(strings.ToLower(filepath.ToSlash(dir)), "/") {
					switch part {
					case "prod", "production", "staging", "dev", "development", "test", "qa":
						r.Environments[part]++
					}
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					r.Incomplete = true
				}
				return nil
			}
		}
	}
	err := walk(".", 0)
	return r, err
}
