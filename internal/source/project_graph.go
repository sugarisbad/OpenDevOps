package source

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type ProjectNode struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Origin string `json:"origin"`
	Line   int    `json:"line"`
	Name   string `json:"name,omitempty"`
}
type ProjectEdge struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Relation string `json:"relation"`
	Line     int    `json:"line"`
}
type ProjectGraph struct {
	Nodes      []ProjectNode `json:"nodes"`
	Edges      []ProjectEdge `json:"edges"`
	Unresolved int           `json:"unresolved"`
}
type graphItem struct {
	node  ProjectNode
	scope string
	tags  map[string]string
	refs  []graphRef
}
type graphRef struct {
	name, kind, rel string
	line            int
}
type graphBuilder struct {
	items        []graphItem
	names        bool
	bytes, files int
	partial      bool
}

func projectID(v string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(v)))[:16] }

var safeService = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$")

func field(n *yaml.Node, keys ...string) *yaml.Node {
	for _, key := range keys {
		if n == nil || n.Kind != yaml.MappingNode {
			return nil
		}
		var next *yaml.Node
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				next = n.Content[i+1]
				break
			}
		}
		n = next
	}
	return n
}
func scalar(n *yaml.Node) string {
	if n != nil && n.Kind == yaml.ScalarNode && n.Tag == "!!str" {
		return n.Value
	}
	return ""
}
func pairs(n *yaml.Node, fn func(*yaml.Node, *yaml.Node)) {
	if n != nil && n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			fn(n.Content[i], n.Content[i+1])
		}
	}
}
func simpleYAML(n *yaml.Node, budget *int, depth int) bool {
	*budget--
	if *budget < 0 || depth > 48 || n.Kind == yaml.AliasNode || n.Anchor != "" {
		return false
	}
	if n.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || seen[k.Value] || k.Value == "<<" {
				return false
			}
			seen[k.Value] = true
		}
	}
	for _, c := range n.Content {
		if !simpleYAML(c, budget, depth+1) {
			return false
		}
	}
	return true
}
func (g *graphBuilder) add(path, scope, kind, name string, line int) *graphItem {
	if !safeService.MatchString(name) || len(g.items) >= 512 {
		g.partial = true
		return nil
	}
	n := ProjectNode{ID: projectID(scope + "\x00" + kind + "\x00" + name), Kind: kind, Origin: projectID(path), Line: line}
	if g.names && !inventoryCredential.MatchString(name) {
		n.Name = name
	}
	g.items = append(g.items, graphItem{node: n, scope: scope})
	return &g.items[len(g.items)-1]
}
func (g *graphBuilder) parse(path, signal string, n *yaml.Node) {
	if signal == "compose" {
		services := field(n, "services")
		if services == nil || services.Kind != yaml.MappingNode {
			g.partial = true
			return
		}
		pairs(services, func(k, v *yaml.Node) {
			a := g.add(path, path, "compose", scalar(k), k.Line)
			if a == nil {
				return
			}
			deps := field(v, "depends_on")
			if deps == nil {
				return
			}
			ref := func(key *yaml.Node) {
				a.refs = append(a.refs, graphRef{scalar(key), "compose", "depends_on", key.Line})
			}
			switch deps.Kind {
			case yaml.SequenceNode:
				for _, key := range deps.Content {
					ref(key)
				}
			case yaml.MappingNode:
				pairs(deps, func(k, v *yaml.Node) { ref(k) })
			default:
				g.partial = true
			}
		})
		return
	}
	if signal == "helm" {
		a := g.add(path, path, "chart", scalar(field(n, "name")), n.Line)
		if a == nil {
			return
		}
		index := len(g.items) - 1
		deps := field(n, "dependencies")
		if deps == nil {
			return
		}
		if deps.Kind != yaml.SequenceNode {
			g.partial = true
			return
		}
		for _, d := range deps.Content {
			name := scalar(field(d, "name"))
			if alias := scalar(field(d, "alias")); alias != "" {
				name = alias
			}
			if g.add(path, path, "chart-dependency", name, d.Line) != nil {
				g.items[index].refs = append(g.items[index].refs, graphRef{name, "chart-dependency", "requires", d.Line})
			}
		}
		return
	}
	kind := scalar(field(n, "kind"))
	if kind == "Secret" || kind == "ConfigMap" {
		return
	}
	if kind != "Deployment" && kind != "Service" && kind != "Ingress" {
		g.partial = true
		return
	}
	ns := scalar(field(n, "metadata", "namespace"))
	if ns == "" {
		if field(n, "metadata", "namespace") != nil {
			g.partial = true
			return
		}
		ns = "default"
	}
	scope := filepath.ToSlash(filepath.Dir(path)) + "\x00" + ns
	a := g.add(path, scope, kind, scalar(field(n, "metadata", "name")), n.Line)
	if a == nil {
		return
	}
	if kind == "Ingress" {
		add := func(b *yaml.Node) {
			if b == nil {
				return
			}
			if name := scalar(field(b, "service", "name")); name != "" {
				a.refs = append(a.refs, graphRef{name, "Service", "routes_to", b.Line})
			} else {
				g.partial = true
			}
		}
		add(field(n, "spec", "defaultBackend"))
		if rules := field(n, "spec", "rules"); rules != nil {
			for _, rule := range rules.Content {
				if paths := field(rule, "http", "paths"); paths != nil {
					for _, p := range paths.Content {
						add(field(p, "backend"))
					}
				}
			}
		}
		return
	}
	tags := field(n, "spec", "selector")
	if kind == "Deployment" {
		tags = field(n, "spec", "template", "metadata", "labels")
	}
	a.tags = map[string]string{}
	pairs(tags, func(k, v *yaml.Node) {
		if scalar(k) == "" || scalar(v) == "" {
			g.partial = true
			return
		}
		a.tags[scalar(k)] = scalar(v)
	})
}
func (g *graphBuilder) read(root *os.Root, path, kind string, meta os.FileInfo) {
	if kind != "compose" && kind != "kubernetes" && kind != "helm" {
		return
	}
	g.files++
	if g.files > 128 || meta.Size() > 256<<10 || g.bytes+int(meta.Size()) > 2<<20 {
		g.partial = true
		return
	}
	f, e := root.Open(path)
	if e != nil {
		g.partial = true
		return
	}
	defer f.Close()
	fi, e := f.Stat()
	if e != nil || !os.SameFile(fi, meta) || !fi.Mode().IsRegular() {
		g.partial = true
		return
	}
	b, e := io.ReadAll(io.LimitReader(f, meta.Size()+1))
	if e != nil || int64(len(b)) != meta.Size() {
		g.partial = true
		return
	}
	g.bytes += len(b)
	dec := yaml.NewDecoder(bytes.NewReader(b))
	budget := 12000
	for doc := 0; ; doc++ {
		var n yaml.Node
		err := dec.Decode(&n)
		if err == io.EOF {
			if doc == 0 {
				g.partial = true
			}
			return
		}
		if err != nil || doc >= 64 || len(n.Content) != 1 || !simpleYAML(&n, &budget, 0) {
			g.partial = true
			return
		}
		g.parse(filepath.ToSlash(path), kind, n.Content[0])
	}
}
func (g *graphBuilder) finish() ProjectGraph {
	result := ProjectGraph{Nodes: []ProjectNode{}, Edges: []ProjectEdge{}}
	ids := map[string]int{}
	for _, a := range g.items {
		ids[a.node.ID]++
	}
	for _, a := range g.items {
		if ids[a.node.ID] != 1 {
			g.partial = true
			continue
		}
		result.Nodes = append(result.Nodes, a.node)
		link := func(to, relation string, line int) {
			if ids[to] != 1 {
				result.Unresolved++
				return
			}
			if len(result.Edges) >= 2048 {
				g.partial = true
				return
			}
			result.Edges = append(result.Edges, ProjectEdge{a.node.ID, to, relation, line})
		}
		for _, r := range a.refs {
			link(projectID(strings.Join([]string{a.scope, r.kind, r.name}, "\x00")), r.rel, r.line)
		}
		if a.node.Kind == "Service" && len(a.tags) > 0 {
			found := false
			for _, d := range g.items {
				if d.node.Kind != "Deployment" || d.scope != a.scope {
					continue
				}
				match := true
				for k, v := range a.tags {
					if d.tags[k] != v {
						match = false
						break
					}
				}
				if match {
					link(d.node.ID, "selects", a.node.Line)
					found = true
				}
			}
			if !found {
				result.Unresolved++
			}
		}
	}
	sort.Slice(result.Nodes, func(i, j int) bool { return result.Nodes[i].ID < result.Nodes[j].ID })
	sort.Slice(result.Edges, func(i, j int) bool {
		a, b := result.Edges[i], result.Edges[j]
		if a.From != b.From {
			return a.From < b.From
		}
		if a.To != b.To {
			return a.To < b.To
		}
		return a.Line < b.Line
	})
	return result
}
func ScanProjectGraph(ctx context.Context, path string, names bool) (ProjectInventory, error) {
	g := graphBuilder{names: names}
	report, err := scanProject(ctx, path, &g)
	graph := g.finish()
	report.Graph = &graph
	report.Incomplete = report.Incomplete || g.partial
	return report, err
}
