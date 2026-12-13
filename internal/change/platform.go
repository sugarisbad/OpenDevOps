package change

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type PlatformResult struct {
	Status    string `json:"status"`
	PlanID    string `json:"plan_id,omitempty"`
	Completed int    `json:"completed"`
}

type platformState struct {
	Spec    string                  `json:"spec_sha256"`
	Owner   string                  `json:"owner"`
	Records []source.PlatformRecord `json:"records"`
	Pending bool                    `json:"pending"`
}

type platformDriver interface {
	Scope() string
	Evidence() string
	Recheck(context.Context) error
	Read(context.Context, int, string) (source.PlatformRecord, error)
	Create(context.Context, int, string) (source.PlatformRecord, error)
	Wait(context.Context, int, string, source.PlatformRecord) error
}

type platformRunner struct {
	driver   platformDriver
	confirm  func(context.Context, string) string
	progress func(string)
}

// Platform is entered only after the user has reviewed the preview and
// authorized live reads. Each new object uses Kubernetes create, never apply.
func Platform(ctx context.Context, s source.PlatformSpec, confirm func(context.Context, string) string, progress func(string)) (result PlatformResult, err error) {
	return applyStack(ctx, s, source.OpenPlatform, confirm, progress)
}

func Observe(ctx context.Context, s source.ObserveSpec, confirm func(context.Context, string) string, progress func(string)) (result PlatformResult, err error) {
	return applyStack(ctx, s, source.OpenObserve, confirm, progress)
}

type namespaceStack interface {
	source.PlatformSpec | source.ObserveSpec
	Objects() ([]source.PlatformObject, error)
}

func applyStack[S namespaceStack](ctx context.Context, s S, open func(context.Context, S) (*source.PlatformClient, error), confirm func(context.Context, string) string, progress func(string)) (result PlatformResult, err error) {
	result.Status = "read_failed"
	path, err := config.Path()
	if err != nil {
		return result, err
	}
	client, err := open(ctx, s)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, client.Close()) }()
	return runStack(ctx, filepath.Dir(path), platformRunner{client, confirm, progress}, s)
}

// reconcile requires a prefix of exactly recorded UIDs and admitted specs.
// Only the pending entry can be recovered from a lost create response, and
// the driver still checks its per-object creation marker and desired fields.
func (r platformRunner) reconcile(ctx context.Context, state *platformState, n int) error {
	if err := r.driver.Recheck(ctx); err != nil {
		return err
	}
	for i := range n {
		got, err := r.driver.Read(ctx, i, state.Owner)
		if err != nil {
			return err
		}
		switch {
		case i < len(state.Records):
			if got != state.Records[i] {
				return errors.New("recorded platform resource changed or disappeared")
			}
		case got.UID == "":
		case i == len(state.Records) && state.Pending:
			state.Records = append(state.Records, got)
			state.Pending = false
		default:
			return errors.New("platform name collision; use a different application name")
		}
	}
	return nil
}

func runStack[S namespaceStack](ctx context.Context, dir string, r platformRunner, s S) (result PlatformResult, err error) {
	result.Status = "invalid"
	objects, err := s.Objects()
	if err != nil {
		return result, err
	}
	if r.confirm == nil || r.progress == nil || r.driver == nil {
		return result, errors.New("missing platform review callbacks")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	scope := r.driver.Scope()
	var name, operation, category string
	switch spec := any(s).(type) {
	case source.PlatformSpec:
		name, operation, category = spec.Name, "platform", "platforms"
	case source.ObserveSpec:
		name, operation, category = spec.Name, "observe", "observability"
	}
	key := digest([]string{scope, name})
	store, err := openJournal(dir, category, key)
	if err != nil {
		return result, err
	}
	defer store.close()
	spec := digest([]any{scope, s, objects})
	var state platformState
	if err := store.read(&state); errors.Is(err, os.ErrNotExist) {
		state = platformState{Spec: spec, Owner: digest(rand.Text())[:16]}
	} else if err != nil || state.Spec != spec || !stackOwner.MatchString(state.Owner) || len(state.Records) > len(objects) ||
		state.Pending && len(state.Records) == len(objects) {
		return result, errStackData
	}
	for _, rec := range state.Records {
		if rec.UID == "" || !auditPlanID.MatchString(rec.SpecHash) {
			return result, errStackData
		}
	}
	result.Status = "read_failed"
	if err := r.reconcile(ctx, &state, len(objects)); err != nil {
		return result, err
	}
	result.Completed = len(state.Records)
	label := func(i int) string {
		obj := objects[i]
		return obj["kind"].(string) + "/" + obj["metadata"].(source.PlatformObject)["name"].(string)
	}
	r.progress(fmt.Sprintf("Namespace identity: %s | %d/%d recorded | create only", scope, result.Completed, len(objects)))
	for i := range objects {
		action := "Create "
		if i < result.Completed {
			action = "Verify "
		}
		r.progress(action + label(i))
	}
	audit, err := OpenAudit(dir)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, audit.Close()) }()
	expires := time.Now().UTC().Add(approvalWindow)
	result.PlanID = digest([]any{operation, rand.Text(), state, r.driver.Evidence(), expires})
	record := func(stage string) error {
		result.Status = stage
		return audit.appendEvent(struct {
			FixEvent
			Operation string `json:"operation"`
			Completed int    `json:"completed"`
		}{FixEvent{Time: time.Now().UTC(), PlanID: result.PlanID, Stage: stage}, operation, result.Completed})
	}
	stop := func(stage string, cause error) (PlatformResult, error) {
		err := record(stage)
		return result, errors.Join(cause, err)
	}
	if err := record("prepared"); err != nil {
		return result, err
	}
	review, end := context.WithDeadline(ctx, expires)
	answer := r.confirm(review, result.PlanID)
	end()
	if ctx.Err() != nil {
		return stop("cancelled", ctx.Err())
	}
	if !time.Now().Before(expires) {
		return stop("expired", errors.New("platform approval expired"))
	}
	if answer == "" || answer != result.PlanID {
		return stop("declined", errors.New("exact platform approval required"))
	}
	if err := record("approved"); err != nil {
		return result, err
	}
	reviewed := digest(state)
	if err := r.reconcile(ctx, &state, len(objects)); err != nil || digest(state) != reviewed {
		return stop("stale", errors.New("platform changed during approval; review again"))
	}
	wait := func(i int) error {
		r.progress("Verify " + label(i))
		if err := r.driver.Wait(ctx, i, state.Owner, state.Records[i]); err != nil {
			return fmt.Errorf("%s: %w", label(i), err)
		}
		return nil
	}
	if err := store.save(state); err != nil {
		return stop("state_failed", err)
	}
	for i, obj := range objects {
		if ctx.Err() != nil {
			return stop("cancelled", ctx.Err())
		}
		if i == len(state.Records) {
			r.progress("Create " + label(i))
			state.Pending = true
			if err := store.save(state); err != nil {
				return stop("state_failed", err)
			}
			if err := record("write_started"); err != nil {
				return result, err
			}
			rec, err := r.driver.Create(ctx, i, state.Owner)
			if err != nil || rec.UID == "" || !auditPlanID.MatchString(rec.SpecHash) {
				return stop("write_uncertain", errors.Join(errors.New("check "+label(i)+" before retrying"), err))
			}
			state.Records = append(state.Records, rec)
			state.Pending = false
			if err := store.save(state); err != nil {
				return stop("state_failed", err)
			}
			result.Completed++
			if err := record("applied"); err != nil {
				return result, err
			}
		}
		// PVC binding can require a scheduled Pod. Wait after creating the
		// StatefulSet, before allowing the application or snapshot to start.
		if obj["kind"] == "StatefulSet" {
			if err := wait(i); err != nil {
				return stop("verify_failed", err)
			}
		}
	}
	for i := range objects {
		if err := wait(i); err != nil {
			return stop("verify_failed", err)
		}
	}
	if err := r.reconcile(ctx, &state, len(objects)); err != nil {
		return stop("verify_failed", err)
	}
	return stop("verified", nil)
}
