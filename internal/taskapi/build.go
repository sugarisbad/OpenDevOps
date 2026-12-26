package taskapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type BuildReview struct {
	Workload Workload            `json:"workload"`
	Build    source.CheckedBuild `json:"build"`
	Target   string              `json:"target"`
	State    string              `json:"state"`
	Plan     string              `json:"plan"`
	Binding  string              `json:"binding"`
}

func (p *project) inspectBuild(t *Task, consume bool) (*BuildReview, string) {
	dir := filepath.Join(p.buildRoot, p.name)
	for _, name := range []string{"expected.json", "trusted.pem", "signed.json"} {
		st, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || !st.Mode().IsRegular() {
			return nil, "invalid_policy"
		}
	}
	read := func(name string) string {
		path := filepath.Join(dir, name)
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() || st.Size() > 256 {
			return ""
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	target, state := read("target"), read("state.sha256")
	plan := read("plan.sha256")
	if !projectName.MatchString(target) || !tokenPattern.MatchString(state) || !tokenPattern.MatchString(plan) ||
		digest("iac-plan-v1/"+p.name+"/"+target+"/"+state+"/"+plan) != t.Input {
		return nil, "plan_changed"
	}
	if !matchSnapshot(filepath.Join(dir, "state"), state) {
		return nil, "state_changed"
	}
	if !matchSnapshot(filepath.Join(dir, "plan.json"), plan) {
		return nil, "plan_changed"
	}
	var review BuildReview
	review.Target, review.State, review.Plan = target, state, plan
	var reason string
	status := source.CheckTaskBuild(dir, func(b source.CheckedBuild) bool {
		review.Build = b
		if read("commit") != b.SHA || !matchSnapshot(filepath.Join(dir, "artifact"), strings.TrimPrefix(b.Digest, "sha256:")) {
			return false
		}
		review.Workload, reason = inspectImage(dir, plan, state, b.Digest)
		if reason != "" {
			return false
		}
		data, _ := json.Marshal([]any{"signed-plan-v1", p.name, t.ID, t.Actor, t.Input, review})
		review.Binding = digest(string(data))
		return t.Proof == nil || reflect.DeepEqual(*t.Proof, review)
	}, consume)
	if reason != "" {
		return nil, reason
	}
	if status != "ok" {
		return nil, status
	}
	return &review, ""
}

func (p *project) revalidate(t *Task, now time.Time, consume bool) bool {
	if t.Proof == nil {
		return true
	}
	_, reason := p.inspectBuild(t, consume)
	if reason == "" && !time.Now().Before(t.Deadline) {
		reason = "expired"
	}
	if reason == "" {
		return true
	}
	t.State = "cancelled"
	t.Refusal = reason
	t.lease = ""
	p.record(now, t.ID, "system", "cancelled")
	return false
}

// Preflight lets the broker operator diagnose a bundle before asking for approval.
// It never consumes the run or authorizes a task.
func Preflight(root, name string) (string, string) {
	if !filepath.IsAbs(root) || !projectName.MatchString(name) {
		return "", "invalid_scope"
	}
	dir := filepath.Join(root, name)
	state := boundedFile(dir, "state")
	plan := boundedFile(dir, "plan.json")
	target := strings.TrimSpace(string(boundedFile(dir, "target")))
	hash, err := PlanFingerprint(name, target, digest(string(state)), plan)
	if err != nil {
		return "", "invalid_plan"
	}
	p := project{name: name, buildRoot: root}
	_, reason := p.inspectBuild(&Task{Input: hash}, false)
	if reason != "" {
		return "", reason
	}
	return hash, ""
}
