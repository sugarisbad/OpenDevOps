package source

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

var craftSlug = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$")

type CraftReport struct {
	State          string `json:"state"`
	CommitVerified bool   `json:"commit_verified"`
}

func CraftSnapshot(slug string, b []byte) CraftReport {
	var row struct{ ID, Slug, Status string }
	if !craftSlug.MatchString(slug) || !analysis.UniqueJSON(b) || json.Unmarshal(b, &row) != nil || row.ID == "" || row.Slug != slug {
		return CraftReport{State: "invalid_response"}
	}
	switch row.Status {
	case "created", "prepared", "processing", "success", "failed", "canceled", "timeout", "skipped", "awaiting_approval":
		return CraftReport{State: row.Status}
	default:
		return CraftReport{State: "unknown"}
	}
}

// ReadCraftRun sends no credentials, follows no redirects and never requests logs.
func ReadCraftRun(ctx context.Context, org, repo, slug string, approve func(string) bool) CraftReport {
	return craftRun(ctx, "https://api.sourcecraft.tech", org, repo, slug, approve, nil)
}
func craftRun(ctx context.Context, base, org, repo, slug string, approve func(string) bool, tr http.RoundTripper) CraftReport {
	if ctx.Err() != nil {
		return CraftReport{State: craftFailure(ctx.Err())}
	}
	if !craftSlug.MatchString(org) || !craftSlug.MatchString(repo) || !craftSlug.MatchString(slug) || approve == nil {
		return CraftReport{State: "invalid_scope"}
	}
	path := "/repos/" + org + "/" + repo + "/cicd/runs/" + slug
	if !approve(base + path) {
		return CraftReport{State: "cancelled"}
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if e != nil {
		return CraftReport{State: "invalid_scope"}
	}
	req.Header.Set("Accept", "application/json")
	client := http.Client{Transport: tr, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return CraftReport{State: craftFailure(e)}
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		state := map[int]string{401: "unauthorized", 403: "forbidden", 404: "not_found", 429: "rate_limited"}[res.StatusCode]
		if res.StatusCode == 429 {
			state = retryStatus(res.Header.Get("Retry-After"), time.Now())
		}
		if state == "" {
			state = "unavailable"
		}
		return CraftReport{State: state}
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil {
		return CraftReport{State: craftFailure(e)}
	}
	if len(b) > limit {
		return CraftReport{State: "invalid_response"}
	}
	return CraftSnapshot(slug, b)
}
func craftFailure(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	return "unavailable"
}
