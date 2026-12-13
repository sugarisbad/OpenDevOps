// Package change executes the small set of explicitly approved write operations.
package change

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const Operation = "scale-deployment"
const approvalWindow = 5 * time.Minute

// Request is a dry run: validation never opens a file or contacts a cluster.
type Request struct {
	Target source.ScaleTarget `json:"target"`
	Engine string             `json:"engine,omitempty"`
	From   int                `json:"from"`
	To     int                `json:"to"`
}

func (r Request) Validate() error {
	if r.Engine != "" && r.Engine != "terraform" && r.Engine != "ansible" {
		return errors.New("choose --engine terraform or ansible")
	}
	if err := source.ValidateScaleTarget(r.Target); err != nil {
		return err
	}
	if r.From < 1 || r.From > 100 || r.To < 1 || r.To > 100 || r.From == r.To {
		return errors.New("choose distinct --from and --to replica counts between 1 and 100")
	}
	return nil
}

// Review is held in memory for one attempt. The approval callback gets a copy.
type Review struct {
	Request
	source.ScaleEvidence
	Before  source.ScaleState `json:"before"`
	Expires time.Time         `json:"expires"`
	Nonce   string            `json:"nonce"`
}

func (p Review) ID() string {
	// A fixed schema with no maps or user-defined JSON encoders. Include the
	// operation and recovery policy so approval covers both possible writes.
	data, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(append([]byte(Operation+":v1:conditional-rollback\n"), data...))
	return hex.EncodeToString(sum[:])
}

type Result struct {
	source.ScaleEvidence
	Status string `json:"status"`
	PlanID string `json:"plan_id,omitempty"`
}

type Scaler interface {
	Get(context.Context, source.ScaleTarget) (source.ScaleState, error)
	Set(context.Context, source.ScaleTarget, source.ScaleState, int) (source.ScaleState, error)
}

type Runner struct {
	Cluster Scaler
	Record  func(Event) error
	Confirm func(context.Context, Review) string
	now     func() time.Time
}

// Run never loads caller-supplied plans. A new review binds a one-time
// approval to the observed UID, resourceVersion, replicas, target and expiry.
func (r Runner) Run(ctx context.Context, req Request) (Result, error) {
	return r.run(ctx, req, nil)
}

// RunObserved requires the live scale to match the incident observation
// before preparing tools or requesting approval.
func (r Runner) RunObserved(ctx context.Context, req Request, observed source.ScaleState) (Result, error) {
	if !validScaleID(observed.UID) || !validScaleID(observed.ResourceVersion) || observed.Replicas != req.From {
		return Result{Status: "invalid"}, errors.New("provide an observed Deployment UID, resource version and replica count matching --from")
	}
	return r.run(ctx, req, &observed)
}

func validScaleID(s string) bool {
	return s != "" && utf8.ValidString(s) && strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0
}

func (r Runner) run(ctx context.Context, req Request, observed *source.ScaleState) (result Result, runErr error) {
	if err := req.Validate(); err != nil {
		return Result{Status: "invalid"}, err
	}
	if r.now == nil {
		r.now = time.Now
	}
	if ctx.Err() != nil {
		return Result{Status: "cancelled"}, ctx.Err()
	}
	before, readErr := r.Cluster.Get(ctx, req.Target)
	drifted := observed != nil && readErr == nil && before != *observed
	review := Review{Request: req, Before: before, Nonce: rand.Text()}
	var plan *source.ScalePlan
	if req.Engine != "" && !drifted && readErr == nil && before.Replicas == req.From && before.UID != "" && before.ResourceVersion != "" {
		plan, _ = source.PrepareScale(ctx, req.Engine, req.Target, before, req.To)
		if plan != nil {
			defer func() { runErr = errors.Join(runErr, plan.Close()) }()
			review.ScaleEvidence = plan.Evidence()
			r.Cluster = plan.Scaler()
		}
	}
	review.Expires = r.now().UTC().Add(approvalWindow)
	result = Result{PlanID: review.ID(), ScaleEvidence: review.ScaleEvidence}
	if result.PlanID == "" {
		return Result{Status: "invalid"}, errors.New("cannot identify change plan")
	}
	record := func(stage string) error {
		result.Status = stage
		return r.Record(Event{Time: r.now().UTC(), PlanID: result.PlanID, Stage: stage, From: req.From, To: req.To, Engine: req.Engine})
	}
	abort := func(stage, reason string) (Result, error) {
		err := record(stage)
		return result, errors.Join(errors.New(reason), err)
	}
	if ctx.Err() != nil {
		return abort("cancelled", "change cancelled before approval")
	}
	if drifted {
		return abort("stale", "Deployment changed since observation; review the target again")
	}
	if readErr != nil || before.UID == "" || before.ResourceVersion == "" {
		return abort("read_failed", "cannot read Deployment scale; check kubectl, target and access")
	}
	if before.Replicas != req.From {
		return abort("stale", "current replicas do not match --from; review the target again")
	}
	if req.Engine != "" && plan == nil {
		return abort("engine_failed", "cannot prepare "+req.Engine+" scale patch; check the engine and kubectl versions")
	}
	if err := record("prepared"); err != nil {
		return result, err
	}
	promptCtx, cancel := context.WithTimeout(ctx, approvalWindow)
	answer := r.Confirm(promptCtx, review)
	timedOut := promptCtx.Err() == context.DeadlineExceeded
	cancel()
	if ctx.Err() != nil {
		return abort("cancelled", "change cancelled before write")
	}
	if timedOut || !r.now().Before(review.Expires) {
		return abort("expired", "approval expired; start a fresh review")
	}
	if answer != result.PlanID {
		return abort("declined", "exact approval required; no write attempted")
	}
	if err := record("approved"); err != nil {
		return result, err
	}
	if plan != nil {
		if err := record("engine_started"); err != nil {
			return result, err
		}
		err := plan.Execute(ctx)
		switch {
		case ctx.Err() != nil:
			return abort("cancelled", "change cancelled before write")
		case errors.Is(err, source.ErrScaleDrift):
			return abort("stale", "reviewed inputs or tools changed; no write attempted")
		case err != nil:
			return abort("engine_failed", "engine execution or patch validation failed; no write attempted")
		}
	}
	current, err := r.Cluster.Get(ctx, req.Target)
	if errors.Is(err, source.ErrScaleDrift) {
		return abort("stale", "kubectl changed; no write attempted")
	}
	if err != nil {
		return abort("read_failed", "cannot recheck scale; no write attempted")
	}
	if current != before {
		return abort("stale", "Deployment changed since review; no write attempted")
	}
	if err := record("write_started"); err != nil {
		return result, err
	}
	if ctx.Err() != nil {
		return abort("cancelled", "change cancelled before write")
	}
	if !r.now().Before(review.Expires) {
		return abort("expired", "approval expired before write")
	}

	// Set also checks the exact state atomically on the server. An error may
	// mean a lost response: never retry or compensate an unconfirmed write.
	applied, err := r.Cluster.Set(ctx, req.Target, before, req.To)
	if errors.Is(err, source.ErrScaleDrift) {
		return abort("stale", "kubectl changed; no write attempted")
	}
	if err != nil || applied.UID != before.UID || applied.Replicas != req.To || applied.ResourceVersion == "" || applied.ResourceVersion == before.ResourceVersion {
		return abort("write_uncertain", "scale write not confirmed; inspect the Deployment before any further changes")
	}
	auditErr := record("applied")
	check, err := r.Cluster.Get(ctx, req.Target)
	if err == nil && check.UID == before.UID && check.Replicas == req.To {
		finalErr := record("verified")
		return result, errors.Join(auditErr, finalErr)
	}
	auditErr = errors.Join(auditErr, record("verify_failed"))
	// A successful read showing different state is evidence of another writer.
	// Only compensate an unreadable result, with the *returned* version.
	if err == nil || errors.Is(err, source.ErrScaleDrift) || ctx.Err() != nil || auditErr != nil {
		skipped := record("rollback_skipped")
		return result, errors.Join(errors.New("verification failed; rollback skipped, inspect current scale"), auditErr, skipped)
	}
	if err := record("rollback_started"); err != nil {
		return result, errors.Join(errors.New("cannot audit rollback; inspect current scale"), err)
	}
	_, err = r.Cluster.Set(ctx, req.Target, applied, req.From)
	if err != nil {
		return abort("rollback_uncertain", "conditional rollback not confirmed; inspect current scale")
	}
	restored, err := r.Cluster.Get(ctx, req.Target)
	if err != nil || restored.UID != before.UID || restored.Replicas != req.From {
		return abort("rollback_uncertain", "cannot verify rollback; inspect current scale")
	}
	return abort("rolled_back", "verification read failed; original desired count restored and verified")
}
