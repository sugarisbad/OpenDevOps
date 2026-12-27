package agentwire

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/advisor"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"os"
	"strings"
	"time"
)

func IsAI(k string) bool { return k == "ai-qwen" || k == "ai-gigachat" || k == "ai-yandexgpt" }
func Evidence(k string, ids []string) string {
	if !IsAI(k) || len(ids) < 2 || len(ids) > 10 {
		return ""
	}
	prev := ""
	for _, id := range ids {
		if id <= prev || analysis.RuleTitle(id) == "" {
			return ""
		}
		prev = id
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(k+"\n"+strings.Join(ids, ","))))
}
func AIReceipt(p Plan, r string) bool {
	if p.Input == "" || p.Input != Evidence(p.Kind, p.Rules) {
		return false
	}
	for _, id := range p.Rules {
		if r == "suggestion="+id {
			return true
		}
	}
	switch r {
	case "rules:unavailable", "rules:timeout", "rules:credential_missing", "rules:rate_limited", "rules:access_denied", "rules:abstain", "rules:rejected":
		return true
	}
	return false
}
func rank(ctx context.Context, p Plan) string {
	provider := strings.TrimPrefix(p.Kind, "ai-")
	var url, model, folder string
	if provider == "qwen" {
		provider = "local"
		url = "http://127.0.0.1:18089/v1"
		model = "od-pilot"
	} else if provider == "yandexgpt" {
		folder = os.Getenv("OPENDEVOPS_YC_FOLDER")
	}
	if provider != "local" {
		for _, key := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
			if os.Getenv(key) != "" {
				return "rules:unavailable"
			}
		}
	}
	r, e := advisor.RankRules(ctx, provider, folder, url, model, p.Rules, func(s string) bool { return len(s) <= 4096 })
	if e != nil {
		return "rules:unavailable"
	}
	if r.State == "advisory" && AIReceipt(p, "suggestion="+r.Priority) {
		return "suggestion=" + r.Priority
	}
	if AIReceipt(p, "rules:"+r.State) {
		return "rules:" + r.State
	}
	return "rules:rejected"
}
func (c *Client) Rank(ctx context.Context, kind, hash string, share bool) error {
	if !IsAI(kind) || !fingerprint.MatchString(hash) || kind != "ai-qwen" && (!share || os.Getenv("OD_AI_PROJECT") != c.Project) {
		return ErrRefused
	}
	r, e := c.request(ctx, Packet{Op: "poll"}, "")
	if e != nil || r.Job == nil {
		return ErrRefused
	}
	j := r.Job
	p := j.Plan
	now := time.Now().Unix()
	if p.Project != c.Project || p.Device != c.Device() || p.Owner == "" || p.Owner == p.Reviewer || p.Reviewer == "" || p.Kind != kind || p.Input != hash || hash != Evidence(kind, p.Rules) || p.Digest() != j.Digest || j.State != "running" || j.Deadline < now+27 || j.Deadline > p.Until || p.Until > now+300 {
		return ErrRefused
	}
	ctx, cancel := context.WithDeadline(ctx, time.Unix(j.Deadline, 0))
	defer cancel()
	_, e = c.request(ctx, Packet{Op: "complete", Digest: j.Digest, Result: rank(ctx, p)}, "")
	return e
}
