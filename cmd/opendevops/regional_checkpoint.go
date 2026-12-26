package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

// Checkpoints are local comparison hints, never credentials or authorization.
// Do not replay saved strings into the model or invoke tools from disk.
type releaseCheckpoint struct {
	Schema   int       `json:"schema"`
	Phase    string    `json:"phase"`
	Recorded time.Time `json:"recorded_at"`
	Scope    string    `json:"scope_hash"`
	Identity string    `json:"identity_hash"`
	Evidence string    `json:"evidence_hash"`
	Total    int       `json:"observations"`
	Missing  int       `json:"missing"`
}

func releaseHash(v any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func scopeHash(s source.RegionalScope, live bool) string {
	var cloud, ci string
	if live && s.Provider == "selectel" {
		cloud = os.Getenv("OPENDEVOPS_SELECTEL_MKS")
	}
	if live && s.Project != "" {
		ci = os.Getenv("OPENDEVOPS_GITFLIC_URL")
	}
	return releaseHash([]any{s, live, cloud, ci})
}
func releaseIdentity(r analysis.RegionalEvidence) string {
	return releaseHash([]string{r.Cluster.ID, r.Server, r.Deployment.Metadata.UID})
}
func releaseConfidence(state string) string {
	switch state {
	case "ok", "unhealthy", "not_ready", "failed", "image_pull_failed", "digest_mismatch", "unpinned", "canceled", "skipped", "manual", "running", "pending", "created", "preparing", "waiting_for_resource", "scheduled":
		return "observed"
	default:
		return "insufficient"
	}
}
func checkpointFor(s source.RegionalScope, r analysis.RegionalEvidence, checks []analysis.RegionalCheck, live bool, now time.Time) releaseCheckpoint {
	p := releaseCheckpoint{1, "paused", now.UTC(), scopeHash(s, live), releaseIdentity(r), releaseHash(checks), len(checks), 0}
	for _, v := range checks {
		if releaseConfidence(v.State) == "insufficient" {
			p.Missing++
		}
	}
	return p
}
func (p releaseCheckpoint) write(path string) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	e = json.NewEncoder(f).Encode(p)
	if e == nil {
		e = f.Sync()
	}
	return errors.Join(e, f.Close())
}
func (p releaseCheckpoint) validFor(scope string, now time.Time) bool {
	age := now.Sub(p.Recorded)
	return p.Schema == 1 && p.Phase == "paused" && age >= 0 && age < time.Hour && p.Scope == scope && len(p.Identity) == 64 && len(p.Evidence) == 64 && p.Total > 0 && p.Total <= 6 && p.Missing >= 0 && p.Missing <= p.Total
}
func readCheckpoint(path string) (releaseCheckpoint, error) {
	var p releaseCheckpoint
	raw, e := source.ReadSnapshot(filepath.Dir(path), filepath.Base(path))
	if e != nil || len(raw) > 2048 || json.Unmarshal([]byte(raw), &p) != nil {
		return p, errors.New("invalid checkpoint")
	}
	return p, nil
}
func reportRelease(w io.Writer, checks []analysis.RegionalCheck, p releaseCheckpoint) {
	fmt.Fprintf(w, "Collected %s | observations=%d insufficient=%d | service recovery unconfirmed\n", p.Recorded.Format(time.RFC3339), p.Total, p.Missing)
	if v, ok := analysis.RegionalPriority(checks); ok {
		fmt.Fprintf(w, "Next check [%s=%s]: %s\n", v.Source, v.State, v.Next)
	} else {
		fmt.Fprintln(w, "No adverse signal in selected observations. Verify application health independently.")
	}
	for _, v := range checks {
		if releaseConfidence(v.State) == "insufficient" {
			fmt.Fprintf(w, "Missing evidence: %s (%s)\n", v.Source, v.State)
		}
	}
}

// Each inference request is capped at 900 generated tokens in both adapters.
// Reserve a full call even when a provider omits usage. Monetary reservations
// use an operator-supplied per-call ceiling, never guessed provider pricing.
func (o releaseOptions) canRequest(n int) bool {
	if n < 0 || n >= o.calls || 900*(n+1) > o.outputTokens {
		return false
	}
	if o.spend < 0 {
		return true
	}
	return o.perCall > 0 && int64(n+1) <= o.spend/o.perCall
}
