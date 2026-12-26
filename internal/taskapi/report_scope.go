package taskapi

import (
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

type readAPI func(string, string) (object, int)

func pages(get readAPI, path, kind string) []any {
	seen, ids := map[string]bool{}, map[string]bool{}
	token, version := "", ""
	rows := []any{}
	for range 8 {
		q := path
		if token != "" {
			q += "&continue=" + url.QueryEscape(token)
		}
		v, status := get(q, kind)
		m := obj(v["metadata"])
		rv := field(m, "resourceVersion")
		part, ok := v["items"].([]any)
		if status != 200 || v["kind"] != kind+"List" || !ok || len(part) > 200 || rv == "" || version != "" && version != rv {
			return nil
		}
		version = rv
		for _, item := range part {
			id := field(obj(obj(item)["metadata"]), "uid")
			if id == "" || ids[id] {
				return nil
			}
			ids[id] = true
		}
		rows = append(rows, part...)
		if raw, exists := m["continue"]; exists {
			if _, valid := raw.(string); !valid {
				return nil
			}
		}
		token = field(m, "continue")
		if token == "" {
			if n, exists := m["remainingItemCount"]; exists && num(n) != 0 {
				return nil
			}
			return rows
		}
		if seen[token] || len(token) > 4096 {
			return nil
		}
		seen[token] = true
	}
	return nil
}

var labelKey = regexp.MustCompile("^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)?$")

func scopedSelector(spec object) string {
	selector := obj(spec["selector"])
	labels := obj(selector["matchLabels"])
	if len(labels) == 0 || len(labels) > 32 || selector["matchExpressions"] != nil {
		return ""
	}
	var terms []string
	for k, v := range labels {
		val, ok := v.(string)
		if !ok || len(k) > 317 || !labelKey.MatchString(k) || len(val) > 63 || strings.Contains(val, "/") || !labelKey.MatchString(val) {
			return ""
		}
		terms = append(terms, k+"="+val)
	}
	sort.Strings(terms)
	return url.QueryEscape(strings.Join(terms, ","))
}

type platform struct{ os, arch string }

func nodePlatform(get readAPI, node string, cache map[string]platform) platform {
	if p, found := cache[node]; found {
		return p
	}
	if len(cache) >= 16 || len(node) > 253 {
		return platform{}
	}
	for _, part := range strings.Split(node, ".") {
		if !dnsPart.MatchString(part) {
			return platform{}
		}
	}
	v, status := get("/api/v1/nodes/"+node, "Node")
	m := obj(v["metadata"])
	labels := obj(m["labels"])
	info := obj(obj(v["status"])["nodeInfo"])
	p := platform{field(info, "operatingSystem"), field(info, "architecture")}
	if status != 200 || v["kind"] != "Node" || m["name"] != node || field(m, "uid") == "" || m["deletionTimestamp"] != nil ||
		labels["kubernetes.io/os"] != p.os || labels["kubernetes.io/arch"] != p.arch || !dnsPart.MatchString(p.os) || !dnsPart.MatchString(p.arch) {
		return platform{}
	}
	cache[node] = p
	return p
}

func artifactKind(raw []byte, pin string) string {
	if "sha256:"+digest(string(raw)) != pin {
		return ""
	}
	doc := parseObject(raw)
	if num(doc["schemaVersion"]) != 2 {
		return ""
	}
	switch doc["mediaType"] {
	case "application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.list.v2+json":
		if len(items(doc["manifests"])) > 0 && doc["config"] == nil {
			return "index"
		}
	case "application/vnd.oci.image.manifest.v1+json", "application/vnd.docker.distribution.manifest.v2+json":
		if obj(doc["config"]) != nil && items(doc["layers"]) != nil && doc["manifests"] == nil {
			return "manifest"
		}
	}
	return ""
}

// OCI index descriptors are selected only from the authenticated bytes.
// Kubernetes nodeInfo does not attest a CPU variant.
func platformMatch(raw []byte, repo, pin, id string, p platform) string {
	if p.os == "" || p.arch == "" {
		return "unknown"
	}
	sample := analysis.ImageSample{Manifest: string(raw), Repository: repo, CI: pin, Deployment: repo + "@" + pin, Runtime: repo + "@" + id, OS: p.os, Architecture: p.arch}
	r := analysis.CheckImage(sample)
	if r.Matched() {
		return "matched"
	}
	if r.Platform == "matched" && r.Runtime == "mismatch" {
		return "mismatch"
	}
	return "unknown"
}
