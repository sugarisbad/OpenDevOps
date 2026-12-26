package source

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

// RegionalScope contains operator input only. Credentials are resolved after approval.
type RegionalScope struct {
	Provider, Cluster, Project, SHA, Context, Namespace, Deployment, Container, Digest string
}

var (
	regionalID   = regexp.MustCompile("^[a-z0-9]{20}$")
	regionalUUID = regexp.MustCompile("(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
	regionalName = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
)

func (s RegionalScope) Valid() bool { return s.validForCI(true) }
func (s RegionalScope) validForCI(numeric bool) bool {
	cloud := s.Provider != "" || s.Cluster != ""
	if cloud && !(s.Provider == "yandex" && regionalID.MatchString(s.Cluster) || s.Provider == "selectel" && regionalUUID.MatchString(s.Cluster)) {
		return false
	}
	if s.Project != "" || s.SHA != "" {
		if numeric && !regexp.MustCompile("^[1-9][0-9]{0,18}$").MatchString(s.Project) || !regexp.MustCompile("^[a-f0-9]{40}$").MatchString(s.SHA) {
			return false
		}
	}
	if s.Context+s.Namespace+s.Deployment+s.Container+s.Digest != "" {
		return cloud && kubeContextName.MatchString(s.Context) && !inventoryCredential.MatchString(s.Context) && regionalName.MatchString(s.Namespace) && regionalName.MatchString(s.Deployment) && regionalName.MatchString(s.Container) && regexp.MustCompile("^sha256:[a-f0-9]{64}$").MatchString(s.Digest)
	}
	return cloud || s.Project != ""
}

type regionalClient struct {
	base, header, token string
	transport           http.RoundTripper
}

func (c regionalClient) get(ctx context.Context, path string, dst any) string {
	u, e := url.Parse(c.base)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || u.ForceQuery || strings.Contains(u.Path, "..") || c.token == "" {
		return "configuration"
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.base, "/")+path, nil)
	if e != nil {
		return "configuration"
	}
	token := c.token
	if c.header == "Authorization" {
		token = "Bearer " + token
	}
	req.Header.Set(c.header, token)
	req.Header.Set("Accept", "application/json")
	client := http.Client{Transport: c.transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		if errors.Is(e, context.DeadlineExceeded) {
			return "timeout"
		}
		return "unavailable"
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401:
		return "unauthorized"
	case 403:
		return "forbidden"
	case 404:
		return "not_found"
	case 429:
		return retryStatus(res.Header.Get("Retry-After"), time.Now())
	case 200:
	default:
		return "unavailable"
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil {
		if errors.Is(e, context.DeadlineExceeded) {
			return "timeout"
		}
		return "unavailable"
	}
	if len(b) > limit || !analysis.UniqueJSON(b) || json.Unmarshal(b, dst) != nil {
		return "invalid_response"
	}
	return ""
}

// Never echo untrusted header text or automatically retry a paid API call.
func retryStatus(raw string, now time.Time) string {
	seconds, err := strconv.ParseUint(raw, 10, 32)
	if err != nil {
		until, e := http.ParseTime(raw)
		if e != nil || !until.After(now) {
			return "rate_limited"
		}
		seconds = uint64((until.Sub(now) + time.Second - 1) / time.Second)
	}
	if seconds == 0 || seconds > 86400 {
		return "rate_limited"
	}
	return "rate_limited_retry_after_" + strconv.FormatUint(seconds, 10) + "s"
}

func (c regionalClient) cloud(ctx context.Context, s RegionalScope, r *analysis.RegionalEvidence) {
	path := "/clusters/" + s.Cluster
	yc := s.Provider == "yandex"
	if yc {
		r.CloudError = c.get(ctx, path, &r.Cluster)
	} else {
		var data struct{ Cluster analysis.RegionalCluster }
		r.CloudError = c.get(ctx, path, &data)
		r.Cluster = data.Cluster
	}
	if r.CloudError != "" {
		return
	}
	if !strings.EqualFold(s.Cluster, r.Cluster.ID) {
		r.CloudError = "scope_mismatch"
		return
	}
	seen := map[string]bool{}
	ids := map[string]bool{}
	next := ""
	for range 8 {
		p := path + "/nodegroups"
		if yc {
			p = path + "/nodeGroups?pageSize=50"
			if next != "" {
				p += "&pageToken=" + url.QueryEscape(next)
			}
		}
		var page analysis.RegionalPage
		if r.GroupError = c.get(ctx, p, &page); r.GroupError != "" {
			return
		}
		for _, g := range page.NodeGroups {
			parent := g.ClusterID
			if !yc {
				parent = g.Parent
			}
			if !strings.EqualFold(parent, s.Cluster) || g.ID == "" || ids[g.ID] {
				r.GroupError = "invalid_response"
				return
			}
			ids[g.ID] = true
			r.Groups = append(r.Groups, g)
		}
		next = page.NextPageToken
		if next == "" {
			return
		}
		if !yc || seen[next] || len(next) > 2048 {
			break
		}
		seen[next] = true
	}
	r.GroupError = "incomplete"
}
func (c regionalClient) pipelines(ctx context.Context, s RegionalScope, r *analysis.RegionalEvidence) {
	// GitFlic Enterprise supports filtering and descending ID order. Do not
	// trust a successful response for a different commit.
	for page := 1; page <= 8; page++ {
		var rows []analysis.RegionalPipeline
		p := "/api/v4/projects/" + s.Project + "/pipelines?sha=" + s.SHA + "&order_by=id&sort=desc&per_page=50&page=" + strconv.Itoa(page)
		if r.CIError = c.get(ctx, p, &rows); r.CIError != "" {
			return
		}
		if rows == nil || len(rows) > 50 {
			r.CIError = "invalid_response"
			return
		}
		for _, v := range rows {
			if v.SHA == s.SHA {
				r.Pipelines = rows
				return
			}
		}
		if len(rows) < 50 {
			return
		}
	}
	r.CIError = "incomplete"
}
func ReadRegional(ctx context.Context, s RegionalScope) (analysis.RegionalEvidence, error) {
	return ReadRegionalApproved(ctx, s, func(string) bool { return true })
}

// ReadRegionalApproved asks the operator separately before each class of read.
// It never forwards a scope, token or raw API response to a model.
func ReadRegionalApproved(ctx context.Context, s RegionalScope, approve func(string) bool) (analysis.RegionalEvidence, error) {
	var r analysis.RegionalEvidence
	if !s.Valid() || approve == nil {
		return r, errors.New("invalid regional scope")
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	if s.Provider != "" {
		c := regionalClient{"https://mks.api.cloud.yandex.net/managed-kubernetes/v1", "Authorization", os.Getenv("OPENDEVOPS_YC_IAM"), nil}
		if s.Provider == "selectel" {
			c = regionalClient{os.Getenv("OPENDEVOPS_SELECTEL_MKS"), "X-Auth-Token", os.Getenv("OPENDEVOPS_SELECTEL_IAM"), nil}
		}
		if ctx.Err() != nil || !approve("cloud") || ctx.Err() != nil {
			return r, errors.New("cloud read cancelled")
		}
		c.cloud(ctx, s, &r)
		if s.Context != "" && r.CloudError == "" {
			if r.GroupError == "invalid_response" {
				return r, errors.New("ambiguous group identity")
			}
			if ctx.Err() != nil || !approve("kubectl") || ctx.Err() != nil {
				return r, errors.New("Kubernetes read cancelled")
			}
			r.KubeError = regionalKube(ctx, s, &r, run)
		}
	}
	if s.Project != "" {
		c := regionalClient{os.Getenv("OPENDEVOPS_GITFLIC_URL"), "PRIVATE-TOKEN", os.Getenv("OPENDEVOPS_GITFLIC_TOKEN"), nil}
		if ctx.Err() != nil || !approve("gitflic") || ctx.Err() != nil {
			return r, errors.New("pipeline read cancelled")
		}
		c.pipelines(ctx, s, &r)
	}
	return r, nil
}

func regionalKube(ctx context.Context, s RegionalScope, r *analysis.RegionalEvidence, exec func(context.Context, string, ...string) (string, error)) string {
	raw, e := exec(ctx, "kubectl", "config", "view", "--minify", "--context="+s.Context, "-o", "jsonpath={.clusters[0].cluster.server}")
	if e != nil {
		return "unavailable"
	}
	r.Server = strings.TrimSpace(raw)
	if !r.Matches(r.Server, s.Provider == "yandex") {
		return "scope_mismatch"
	}
	for _, get := range []struct {
		resource string
		dst      any
	}{{"deployment/" + s.Deployment, &r.Deployment}, {"replicasets.apps", &r.ReplicaSets}, {"pods", &r.Pods}} {
		raw, e = exec(ctx, "kubectl", "get", get.resource, "--context="+s.Context, "--namespace="+s.Namespace, "--server="+r.Server, "--request-timeout=6s", "-o", "json")
		if e != nil {
			if errors.Is(e, context.DeadlineExceeded) {
				return "timeout"
			}
			return "unavailable"
		}
		if json.Unmarshal([]byte(raw), get.dst) != nil {
			return "invalid_response"
		}
	}
	return ""
}
