package change

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type rolloutDriver interface {
	Evidence() string
	Get(context.Context) (source.RolloutState, error)
	Set(context.Context, source.RolloutState, string) (source.RolloutState, error)
}

func Rollout(ctx context.Context, s source.RolloutSpec, confirm func(context.Context, string) string, progress func(string)) (result DeliveryResult, err error) {
	result.Status = "invalid"
	if err := s.Validate(); err != nil {
		return result, err
	}
	result.Status = "read_failed"
	client, err := source.OpenRollout(ctx, s)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, client.Close()) }()
	cfg, err := config.Path()
	if err != nil {
		return result, err
	}
	return runRollout(ctx, filepath.Dir(cfg), s, client, confirm, progress)
}

var errRolloutStale = errors.New("deployment changed; inspect it before another rollout")
var errRolloutHealth = errors.New("deployment failed to become ready within the rollout window")

func sameRevision(a, b source.RolloutState) bool {
	return a.UID == b.UID && a.Generation == b.Generation && a.Image == b.Image && a.SpecHash == b.SpecHash
}

// Controller status updates change resourceVersion. Only tolerate those
// updates while following the exact admitted generation, image and spec.
func waitRollout(ctx context.Context, d rolloutDriver, want source.RolloutState) error {
	wait, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for {
		current, err := d.Get(wait)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if wait.Err() != nil {
			return errRolloutHealth
		}
		if err != nil {
			return err
		}
		if !sameRevision(current, want) {
			return errRolloutStale
		}
		if current.Failed {
			return errRolloutHealth
		}
		if current.Ready {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wait.Done():
			return errRolloutHealth
		case <-time.After(4 * time.Second):
		}
	}
}

func runRollout(ctx context.Context, dir string, s source.RolloutSpec, d rolloutDriver, confirm func(context.Context, string) string, progress func(string)) (result DeliveryResult, err error) {
	result.Status = "invalid"
	if err := s.Validate(); err != nil {
		return result, err
	}
	if confirm == nil || progress == nil {
		return result, errors.New("missing rollout review")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()
	result.Status = "read_failed"
	before, err := d.Get(ctx)
	if err != nil {
		return result, err
	}
	if !before.Ready || before.Failed || before.Image != s.From || before.UID == "" || before.Version == "" || before.Generation < 1 || !auditPlanID.MatchString(before.SpecHash) {
		return result, errors.New("expected a ready Deployment at the selected source image")
	}
	audit, err := OpenAudit(dir)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, audit.Close()) }()
	r := deliveryReview{&result, audit, "rollout-image"}
	progress(fmt.Sprintf("Deployment UID %q | generation %d | resourceVersion %q", before.UID, before.Generation, before.Version))
	progress("Verify readiness for up to two minutes. On failure, restore the prior image only on the same UID, generation and spec using the latest resourceVersion.")
	if err := r.approve(ctx, []any{"image:v1:conditional-rollback", s, before, d.Evidence()}, confirm); err != nil {
		return result, err
	}
	stop := func(stage string, cause error) (DeliveryResult, error) {
		err := r.stop(stage, cause)
		return result, err
	}
	current, err := d.Get(ctx)
	if err != nil || current != before || ctx.Err() != nil {
		return stop("stale", errRolloutStale)
	}
	if err := r.record("write_started"); err != nil {
		return result, err
	}
	after, err := d.Set(ctx, before, s.To)
	expected := before
	expected.Generation++
	expected.Image = s.To
	if err != nil || !sameRevision(after, expected) || after.Version == before.Version || after.Version == "" {
		return stop("write_uncertain", errors.Join(errors.New("check the Deployment; image patch not confirmed"), err))
	}
	if err := r.record("applied"); err != nil {
		return result, err
	}
	progress("Check the new Deployment revision.")
	err = waitRollout(ctx, d, after)
	if err == nil {
		return stop("verified", nil)
	}
	if !errors.Is(err, errRolloutHealth) || ctx.Err() != nil {
		return stop("verify_failed", err)
	}
	if err := r.record("verify_failed"); err != nil {
		return result, err
	}
	live, err := d.Get(ctx)
	if err != nil || !sameRevision(live, after) || live.Version == "" || ctx.Err() != nil {
		return stop("rollback_skipped", errors.Join(errRolloutStale, err))
	}
	if live.Ready && !live.Failed {
		return stop("verified", nil)
	}
	progress("New image not ready; attempt the approved conditional restore.")
	if err := r.record("rollback_started"); err != nil {
		return result, err
	}
	restored, err := d.Set(ctx, live, s.From)
	expected.Generation++
	expected.Image = s.From
	if err != nil || !sameRevision(restored, expected) || restored.Version == live.Version || restored.Version == "" {
		return stop("rollback_uncertain", errors.Join(errRolloutHealth, err))
	}
	if err := waitRollout(ctx, d, restored); err != nil {
		return stop("rollback_uncertain", err)
	}
	return stop("rolled_back", errors.New("rollout failed; prior image restored and ready"))
}
