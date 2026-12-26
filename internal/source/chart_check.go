package source

import (
	"bytes"
	"context"
	"errors"
	"gopkg.in/yaml.v3"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"time"
)

type ChartPair struct{ Before, After map[string]string }
type ChartReport struct {
	Linted     int `json:"linted"`
	Rendered   int `json:"rendered"`
	Added      int `json:"added"`
	Removed    int `json:"removed"`
	Changed    int `json:"changed"`
	Suppressed int `json:"suppressed"`
}

var chartFile = regexp.MustCompile("^(Chart[.]yaml|values[.]yaml|templates/[a-zA-Z0-9_-]+[.](yaml|tpl))$")
var chartError = errors.New("chart review failed: check local Helm, inputs and rendered resources")

type chartKey struct{ Kind, Namespace, Name string }
type chartObjects map[chartKey]any

func chartResources(raw []byte) (chartObjects, int, error) {
	d := yaml.NewDecoder(bytes.NewReader(raw))
	objects := chartObjects{}
	hidden := 0
	for i := 0; i <= 256; i++ {
		var obj map[string]any
		err := d.Decode(&obj)
		if err == io.EOF {
			return objects, hidden, nil
		}
		if err != nil {
			return nil, 0, chartError
		}
		if obj == nil {
			continue
		}
		kind, _ := obj["kind"].(string)
		switch kind {
		case "Deployment", "StatefulSet", "DaemonSet", "Service", "Ingress", "PersistentVolumeClaim", "Job", "CronJob":
		default:
			hidden++
			continue
		}
		meta, _ := obj["metadata"].(map[string]any)
		name, _ := meta["name"].(string)
		ns, _ := meta["namespace"].(string)
		key := chartKey{kind, ns, name}
		if name == "" || objects[key] != nil {
			return nil, 0, chartError
		}
		objects[key] = obj
	}
	return nil, 0, chartError
}

// Stage only supplied text. No host chart paths, repository updates, plugins,
// cluster credentials, post-renderers or inherited environment.
func renderChart(ctx context.Context, tool string, files map[string]string) (objects chartObjects, hidden int, err error) {
	if len(files) > 64 || files["Chart.yaml"] == "" {
		return nil, 0, chartError
	}
	dir, e := os.MkdirTemp("", "opendevops-helm-")
	if e != nil {
		return nil, 0, chartError
	}
	defer func() {
		if os.RemoveAll(dir) != nil {
			err = chartError
		}
	}()
	if os.MkdirAll(filepath.Join(dir, "chart", "templates"), 0700) != nil {
		return nil, 0, chartError
	}
	for name, body := range files {
		if !chartFile.MatchString(name) || !filepath.IsLocal(name) {
			return nil, 0, chartError
		}
		w, e := os.OpenFile(filepath.Join(dir, "chart", name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return nil, 0, chartError
		}
		_, e = w.WriteString(body)
		if w.Close() != nil || e != nil {
			return nil, 0, chartError
		}
	}
	for _, args := range [][]string{{"lint", "./chart", "--strict"}, {"template", "review", "./chart", "--namespace", "review"}} {
		cmd := exec.CommandContext(ctx, tool, args...)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "USERPROFILE=" + dir, "HELM_PLUGINS=" + filepath.Join(dir, "plugins"), "KUBECONFIG=" + filepath.Join(dir, "absent"), "HELM_CONFIG_HOME=" + dir, "HELM_CACHE_HOME=" + dir, "HELM_DATA_HOME=" + dir}
		cmd.WaitDelay = time.Second
		var out buffer
		cmd.Stdout = &out
		if cmd.Run() != nil || out.overflow {
			return nil, 0, chartError
		}
		if args[0] == "template" {
			return chartResources(out.data.Bytes())
		}
	}
	return nil, 0, chartError
}

func ReviewCharts(ctx context.Context, input ChartPair) (ChartReport, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	tool, err := executable("helm")
	if err != nil || !filepath.IsAbs(tool) {
		return ChartReport{}, chartError
	}
	b, n, err := renderChart(ctx, tool, input.Before)
	if err != nil {
		return ChartReport{}, err
	}
	a, m, err := renderChart(ctx, tool, input.After)
	if err != nil {
		return ChartReport{}, err
	}
	r := ChartReport{Linted: 2, Rendered: 2, Suppressed: n + m}
	for k, v := range a {
		if b[k] == nil {
			r.Added++
		} else if !reflect.DeepEqual(v, b[k]) {
			r.Changed++
		}
	}
	for k := range b {
		if a[k] == nil {
			r.Removed++
		}
	}
	return r, nil
}
