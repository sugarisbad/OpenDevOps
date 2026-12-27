package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type localConfig struct {
	Current  string `json:"current-context"`
	Contexts []struct {
		Name    string
		Context struct{ Cluster, User string }
	}
	Clusters []struct {
		Name    string
		Cluster struct {
			Server string
			CA     []byte `json:"certificate-authority-data"`
		}
	}
	Users []struct {
		Name string
		User struct {
			Cert []byte `json:"client-certificate-data"`
			Key  []byte `json:"client-key-data"`
		}
	}
}

var localName = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")

func allowedAPI(s string) bool {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || s != "https://"+u.Host || u.User != nil {
		return false
	}
	a, e := netip.ParseAddr(u.Hostname())
	return e == nil && a.Is4() && (a.IsGlobalUnicast() || a.String() == "127.0.0.1") && a.String() != "100.100.100.200" && a.String() != "168.63.129.16" && !strings.HasPrefix(a.String(), "0.")
}
func setupWatch(ctx context.Context, c *agentwire.Client, args []string, r io.Reader) error {
	deny := agentwire.ErrRefused
	var cfg localConfig
	raw, e := io.ReadAll(io.LimitReader(r, 1048577))
	if e != nil || len(raw) > 1048576 || len(args) < 3 || len(args) > 10 || json.Unmarshal(raw, &cfg) != nil || cfg.Current == "" || cfg.Current != args[0] || len(cfg.Contexts) != 1 || len(cfg.Clusters) != 1 || len(cfg.Users) != 1 {
		return deny
	}
	user, cluster, x := cfg.Users[0], cfg.Clusters[0], cfg.Contexts[0]
	if x.Name != cfg.Current || x.Context.Cluster != cluster.Name || x.Context.User != user.Name || cluster.Cluster.Server != args[1] || !allowedAPI(args[1]) {
		return deny
	}
	cert, e := tls.X509KeyPair(user.User.Cert, user.User.Key)
	roots := x509.NewCertPool()
	if e != nil || !roots.AppendCertsFromPEM(cluster.Cluster.CA) {
		return deny
	}
	h := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{DisableCompression: true, MaxResponseHeaderBytes: 32768, TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}}}
	type binding struct{ alias, ns, name, uid, revision string }
	read := func(ctx context.Context, b binding) (string, string) {
		path := "/apis/apps/v1/namespaces/" + b.ns + "/deployments/" + b.name
		expected := b.name
		if b.revision != "" {
			expected = "sh.helm.release.v1." + b.name + ".v" + b.revision
			path = "/api/v1/namespaces/" + b.ns + "/secrets/" + expected
		}
		req, e := http.NewRequestWithContext(ctx, "GET", args[1]+path, nil)
		if e != nil {
			return "", "unavailable"
		}
		if b.revision != "" {
			req.Header.Set("Accept", "application/json;as=PartialObjectMetadata;g=meta.k8s.io;v=v1")
		}
		res, e := h.Do(req)
		if e != nil {
			return "", "unavailable"
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return "", "unavailable"
		}
		body, e := io.ReadAll(io.LimitReader(res.Body, 1048577))
		var d struct {
			Metadata struct {
				Namespace, Name, UID string
				Labels               map[string]string
				DeletionTimestamp    *string
			}
		}
		if e != nil || len(body) > 1048576 || json.Unmarshal(body, &d) != nil || d.Metadata.DeletionTimestamp != nil {
			return "", "unavailable"
		}
		if d.Metadata.Namespace != b.ns || d.Metadata.Name != expected || b.uid != "" && d.Metadata.UID != b.uid {
			return "", "identity-changed"
		}
		if b.revision != "" {
			var m struct {
				Kind, APIVersion string
				Data             json.RawMessage
			}
			l := d.Metadata.Labels
			if json.Unmarshal(body, &m) != nil || m.Kind != "PartialObjectMetadata" || m.APIVersion != "meta.k8s.io/v1" || m.Data != nil || l["owner"] != "helm" || l["name"] != b.name || l["version"] != b.revision || l["status"] == "" || d.Metadata.UID == "" {
				return "", "unavailable"
			}
			raw, _ := json.Marshal([]map[string]string{{"name": b.name, "namespace": b.ns, "status": l["status"]}})
			snap, err := agentwire.ParseSnapshot("helm", raw)
			if err != nil {
				return "", "unavailable"
			}
			return d.Metadata.UID, snap.Summary()
		}
		snap, e := agentwire.ParseSnapshot("deployment", body)
		if e != nil {
			return "", "unavailable"
		}
		return d.Metadata.UID, snap.Summary()
	}
	bindings := map[string]binding{}
	var targets []agentwire.Target
	nonce := make([]byte, 32)
	if _, e = rand.Read(nonce); e != nil {
		return deny
	}
	for _, item := range args[2:] {
		alias, path, ok := strings.Cut(item, "=")
		ns, name, slash := strings.Cut(path, "/")
		kind := ""
		name, revision, helm := strings.Cut(name, "@")
		if helm {
			kind = "helm"
			if !regexp.MustCompile("^[1-9][0-9]{0,7}$").MatchString(revision) {
				return deny
			}
		}
		if !ok || !slash || !localName.MatchString(ns) || !localName.MatchString(name) {
			return deny
		}
		b := binding{alias, ns, name, "", revision}
		b.uid, _ = read(ctx, b)
		if b.uid == "" {
			return deny
		}
		data, _ := json.Marshal([]any{nonce, c.Project, args[0], args[1], alias, ns, name, revision, b.uid})
		id := fmt.Sprintf("%x", sha256.Sum256(data))
		bindings[id] = b
		targets = append(targets, agentwire.Target{Kind: kind, Alias: alias, ID: id})
	}
	list, _ := json.Marshal(targets)
	if _, ok := agentwire.Inventory(string(list)); !ok {
		return deny
	}
	c.Targets = targets
	c.Probe = func(ctx context.Context, t agentwire.Target) string {
		b, ok := bindings[t.ID]
		if !ok || t.Alias != b.alias {
			return "unavailable"
		}
		_, result := read(ctx, b)
		return result
	}
	return nil
}
