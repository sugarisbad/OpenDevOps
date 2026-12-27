package agentwire

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/taskapi"
	"time"
)

func LabKind(k string) bool {
	switch k {
	case "terraform-repair", "terraform-rollback", "tofu-repair", "tofu-rollback":
		return true
	}
	return false
}

type Handoff struct{ Kind, Hash, Before string }

func LocalPlan(b []byte) (Handoff, error) {
	v := taskapi.LabAdapter(b)
	if v == nil || !LabKind(v.Adapter+"-"+v.Operation) || v.Snapshot == v.Render {
		return Handoff{}, ErrRefused
	}
	normalized, _ := json.Marshal(v)
	return Handoff{v.Adapter + "-" + v.Operation, fmt.Sprintf("%x", sha256.Sum256(normalized)), v.Snapshot}, nil
}

// No URL, executable, arguments or state from the remote server reach the broker.
func (c *Client) Gate(ctx context.Context, h Handoff, approver string, authorize func(context.Context) (string, error)) error {
	if !LabKind(h.Kind) || !fingerprint.MatchString(h.Hash) || approver == "" {
		return ErrRefused
	}
	r, e := c.request(ctx, Packet{Op: "poll"}, "")
	if e != nil || r.Job == nil {
		return ErrRefused
	}
	j := r.Job
	p := j.Plan
	now := time.Now().Unix()
	if p.Project != c.Project || p.Device != c.Device() || p.Owner == "" || p.Owner == p.Reviewer || p.Reviewer != approver || p.Kind != h.Kind || p.Input != h.Hash || p.Digest() != j.Digest || j.State != "running" || j.Deadline < now+25 || j.Deadline > p.Until || p.Until > now+300 {
		return ErrRefused
	}
	ctx, cancel := context.WithDeadline(ctx, time.Unix(j.Deadline, 0))
	defer cancel()
	if ctx.Err() != nil {
		return ErrRefused
	}
	after, e := authorize(ctx)
	if e != nil || !fingerprint.MatchString(after) || after == h.Before {
		return ErrRefused
	}
	_, e = c.request(ctx, Packet{Op: "complete", Digest: j.Digest, Result: "readback=" + after}, "")
	return e
}
func LabReceipt(k, r string) bool {
	return LabKind(k) && len(r) == 73 && r[:9] == "readback=" && fingerprint.MatchString(r[9:])
}
