package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"io"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func localTarget(c *agentwire.Client, args []string, r io.Reader) error {
	deny := agentwire.ErrRefused
	if len(args) < 2 {
		return deny
	}
	k, a := args[0], args[1]
	var read func(context.Context) string
	var binding string
	switch k {
	case "terraform", "opentofu", "ansible", "ci":
		if len(args) != 2 {
			return deny
		}
		raw, e := io.ReadAll(io.LimitReader(r, 1048577))
		if e != nil {
			return deny
		}
		s, e := agentwire.ParseSnapshot(k, raw)
		if e != nil {
			return deny
		}
		binding = s.Fingerprint()
		read = func(context.Context) string { return s.Summary() }
	case "compose", "systemd":
		if k == "compose" && (len(args) != 4 || args[3] != "--allow-local-docker" || !localName.MatchString(args[2])) || k == "systemd" && (len(args) != 3 || !regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,80}[.]service$").MatchString(args[2])) || runtime.GOOS != "linux" || os.Geteuid() == 0 {
			return deny
		}
		read = func(ctx context.Context) string {
			s, e := collectScoped(ctx, k, args[2])
			if e != nil {
				return "unavailable"
			}
			return s.Summary()
		}
	case "github", "yc":
		if len(args) != 3 {
			return deny
		}
		endpoint, secret := endpointFor(k, args[2])
		if endpoint == "" || secret == "" || len(secret) > 4096 || strings.ContainsAny(secret, " \r\n\t") {
			return deny
		}
		client := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, MaxResponseHeaderBytes: 32768, DisableCompression: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		read = func(ctx context.Context) string { return remoteStatus(ctx, client, k, args[2], endpoint, secret) }
	default:
		return deny
	}
	nonce := make([]byte, 32)
	if _, e := rand.Read(nonce); e != nil {
		return deny
	}
	raw, _ := json.Marshal([]any{nonce, c.Project, args, binding})
	t := agentwire.Target{Alias: a, Kind: k, ID: fmt.Sprintf("%x", sha256.Sum256(raw))}
	list, _ := json.Marshal([]agentwire.Target{t})
	if _, ok := agentwire.Inventory(string(list)); !ok {
		return deny
	}
	c.Targets = []agentwire.Target{t}
	c.Probe = func(ctx context.Context, x agentwire.Target) string {
		if x.ID != t.ID || x.Alias != t.Alias {
			return "unavailable"
		}
		return read(ctx)
	}
	return nil
}
func endpointFor(k, target string) (string, string) {
	p := strings.Split(target, "/")
	if k == "yc" && regexp.MustCompile("^[a-z0-9]{20}/[a-z0-9]{20}$").MatchString(target) {
		return "https://mks.api.cloud.yandex.net/managed-kubernetes/v1/clusters/" + p[1], os.Getenv("OPENDEVOPS_YC_IAM")
	}
	if k == "github" && regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}/[1-9][0-9]{0,17}/[a-f0-9]{40}$").MatchString(target) {
		return "https://api.github.com/repos/" + p[0] + "/" + p[1] + "/actions/runs/" + p[2], os.Getenv("OD_GITHUB_READ_TOKEN")
	}
	return "", ""
}
func remoteStatus(ctx context.Context, h *http.Client, k, target, url, key string) string {
	p := strings.Split(target, "/")
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return "unavailable"
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if k == "github" {
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	res, e := h.Do(req)
	if e != nil {
		return "unavailable"
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "unavailable"
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, 1048577))
	if e != nil || len(raw) > 1048576 {
		return "unavailable"
	}
	if k == "yc" {
		var d struct{ ID, FolderID, Status, Health string }
		if json.Unmarshal(raw, &d) != nil || d.FolderID != p[0] || d.ID != p[1] {
			return "identity-changed"
		}
		if d.Status == "RUNNING" && d.Health == "HEALTHY" {
			return "RUNNING/HEALTHY"
		}
		if d.Health == "UNHEALTHY" || d.Status == "ERROR" {
			return "degraded"
		}
		return "unknown"
	}
	var d struct {
		ID         int64
		Head       string `json:"head_sha"`
		Repository struct {
			Full string `json:"full_name"`
		}
		Status, Conclusion string
	}
	if json.Unmarshal(raw, &d) != nil || d.Head != p[3] || fmt.Sprint(d.ID) != p[2] || d.Repository.Full != p[0]+"/"+p[1] {
		return "identity-changed"
	}
	if d.Status == "completed" {
		switch d.Conclusion {
		case "failure", "success", "cancelled":
			return d.Conclusion
		}
	}
	if d.Status == "queued" || d.Status == "in_progress" {
		return "pending"
	}
	return "unknown"
}
