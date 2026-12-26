package source

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
)

func SelectelProject(ctx context.Context, project, cluster string, approve func(string) bool, tr http.RoundTripper) (string, error) {
	base := os.Getenv("OPENDEVOPS_SELECTEL_MKS")
	u, e := url.Parse(base)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.HasSuffix(strings.TrimSuffix(u.Path, "/"), "/v2") || !regionalUUID.MatchString(cluster) || !regionalUUID.MatchString(project) || approve == nil || !approve(u.Host+" project "+project+" cluster "+cluster) {
		return "", errors.New("invalid or cancelled Selectel scope")
	}
	c := regionalClient{base, "X-Auth-Token", os.Getenv("OPENDEVOPS_SELECTEL_IAM"), tr}
	var res struct {
		Cluster struct {
			ID      string
			Project string `json:"project_id"`
		}
	}
	if state := c.get(ctx, "/clusters/"+cluster, &res); state != "" {
		return state, nil
	}
	if !strings.EqualFold(res.Cluster.ID, cluster) || !strings.EqualFold(res.Cluster.Project, project) {
		return "scope_mismatch", nil
	}
	return "matched", nil
}

// Verify a bucket root against the operator's exact regional catalog domain.
// No network, object names, signatures, tokens or query parameters.
func SelectelBucket(domain, bucket, target string) string {
	u, e := url.Parse(target)
	if e != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(target, "#%") || !validSSHHost(domain) || !strings.Contains(domain, ".") || strings.Contains(domain, ":") || !regexp.MustCompile("^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$").MatchString(bucket) {
		return "invalid"
	}
	if u.Host == bucket+"."+domain && (u.Path == "" || u.Path == "/") {
		return "virtual_hosted"
	}
	if u.Host == domain && (u.Path == "/"+bucket || u.Path == "/"+bucket+"/") {
		return "path_style"
	}
	return "scope_mismatch"
}
