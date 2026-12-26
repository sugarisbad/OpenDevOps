package analysis

import (
	"errors"
	"gopkg.in/yaml.v3"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var probeLine = regexp.MustCompile("^( +port: )([1-9][0-9]{0,4})(\\r?\\n)?$")
var probePath = regexp.MustCompile("^(?:[a-zA-Z0-9_][a-zA-Z0-9_-]*/)*deployment[.]ya?ml$")

func childKey(n *yaml.Node, key string) *yaml.Node {
	if n != nil && n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				return n.Content[i+1]
			}
		}
	}
	return nil
}

func plainTree(n *yaml.Node, depth int) bool {
	if depth > 40 || n.Anchor != "" || n.Kind == yaml.AliasNode || n.Style&yaml.TaggedStyle != 0 {
		return false
	}
	seen := map[string]bool{}
	for i, c := range n.Content {
		if n.Kind == yaml.MappingNode && i%2 == 0 {
			if c.Tag != "!!str" || seen[c.Value] || c.Value == "<<" {
				return false
			}
			seen[c.Value] = true
		}
		if !plainTree(c, depth+1) {
			return false
		}
	}
	return true
}

func probeMatches(data string, line, port int, after bool) bool {
	var doc yaml.Node
	d := yaml.NewDecoder(strings.NewReader(data))
	if d.Decode(&doc) != nil || len(doc.Content) != 1 || !plainTree(&doc, 0) || d.Decode(new(yaml.Node)) != io.EOF {
		return false
	}
	root := doc.Content[0]
	kind, version := childKey(root, "kind"), childKey(root, "apiVersion")
	if kind == nil || kind.Value != "Deployment" || version == nil || version.Value != "apps/v1" {
		return false
	}
	cs := childKey(childKey(childKey(childKey(root, "spec"), "template"), "spec"), "containers")
	if cs == nil || cs.Kind != yaml.SequenceNode {
		return false
	}
	for _, c := range cs.Content {
		probe := childKey(c, "readinessProbe")
		p := childKey(childKey(probe, "httpGet"), "port")
		if p == nil || p.Line != line || p.Tag != "!!int" || (p.Value == strconv.Itoa(port)) != after {
			continue
		}
		for _, k := range []string{"exec", "tcpSocket", "grpc"} {
			if childKey(probe, k) != nil {
				return false
			}
		}
		ports := childKey(c, "ports")
		if ports == nil || ports.Kind != yaml.SequenceNode || len(ports.Content) != 1 {
			return false
		}
		target := childKey(ports.Content[0], "containerPort")
		proto := childKey(ports.Content[0], "protocol")
		return target != nil && target.Tag == "!!int" && target.Value == strconv.Itoa(port) && (proto == nil || proto.Value == "TCP")
	}
	return false
}

func RepairReadiness(path string, line, port int, data string) (string, string, error) {
	bad := errors.New("expected an unambiguous Deployment HTTP readiness port and one matching TCP containerPort")
	if !probePath.MatchString(path) || line < 1 || port < 1 || port > 65535 || len(data) > 256*1024 {
		return "", "", bad
	}
	lines := strings.SplitAfter(data, "\n")
	if line > len(lines) || !probeMatches(data, line, port, false) {
		return "", "", bad
	}
	old := lines[line-1]
	m := probeLine.FindStringSubmatch(old)
	if m == nil {
		return "", "", bad
	}
	next := m[1] + strconv.Itoa(port) + m[3]
	lines[line-1] = next
	updated := strings.Join(lines, "")
	if !probeMatches(updated, line, port, true) {
		return "", "", bad
	}
	return updated, pinDiff(path, line, old, next), nil
}
