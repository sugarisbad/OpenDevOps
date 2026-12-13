package change

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type ProvisionResult struct {
	Status     string `json:"status"`
	PlanID     string `json:"plan_id,omitempty"`
	Completed  int    `json:"completed"`
	Kubeconfig string `json:"kubeconfig,omitempty"`
}

type clusterDriver interface {
	Evidence() string
	ImageID() string
	Create(context.Context, source.ClusterStep, source.ClusterResources, string, string) (source.ClusterResource, error)
	Check(context.Context, source.ClusterStep, source.ClusterResource, string) error
	Delete(context.Context, source.ClusterStep, source.ClusterResource, string, string) error
}

type provisionRunner struct {
	open      func(context.Context, source.ClusterSpec, string, bool) (clusterDriver, error)
	bootstrap func(context.Context, source.ClusterSpec, source.ClusterResources, string) error
	verify    func(context.Context, source.ClusterSpec, string) error
	confirm   func(context.Context, string) string
	progress  func(string)
}

// Provision is the live path only. The caller has already displayed the
// offline preview and obtained permission to read the selected cloud scope.
func Provision(ctx context.Context, s source.ClusterSpec, destroy bool, confirm func(context.Context, string) string, progress func(string)) (ProvisionResult, error) {
	path, err := config.Path()
	if err != nil {
		return ProvisionResult{Status: "invalid"}, err
	}
	r := provisionRunner{
		confirm: confirm, progress: progress,
		bootstrap: source.BootstrapCluster, verify: source.VerifyCluster,
		open: func(ctx context.Context, spec source.ClusterSpec, image string, deleting bool) (clusterDriver, error) {
			if deleting {
				return source.OpenYCForDelete(ctx, spec)
			}
			if err := source.CheckClusterTools(spec); err != nil {
				return nil, err
			}
			driver, err := source.OpenYCPinned(ctx, spec, image)
			if err != nil {
				return nil, err
			}
			return driver, driver.CheckVersion(ctx)
		},
	}
	return r.run(ctx, filepath.Dir(path), s, destroy)
}

// A retry after losing an API response must address the same operation. A
// recreated stack has a different random owner even when all flags match.
func operationKey(owner, action, step string) string {
	b := sha256.Sum256([]byte("yc:v1:" + owner + ":" + action + ":" + step))
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (r provisionRunner) run(ctx context.Context, dir string, s source.ClusterSpec, destroy bool) (result ProvisionResult, err error) {
	result.Status = "invalid"
	if err = s.Validate(); err != nil {
		return result, err
	}
	if r.confirm == nil || r.progress == nil {
		return result, errors.New("missing cluster review callbacks")
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	store, err := openStack(dir, s)
	if err != nil {
		return result, err
	}
	defer store.close()
	state, err := store.load(s, destroy)
	if err != nil {
		return result, err
	}
	steps := s.Steps()
	action := "provision"
	if destroy {
		action = "destroy"
	}
	result.Status = "read_failed"
	driver, err := r.open(ctx, s, state.Image, destroy)
	if err != nil {
		return result, err
	}
	evidence := driver.Evidence()
	if !auditPlanID.MatchString(evidence) || !destroy && state.Evidence != "" && state.Evidence != evidence {
		return result, errors.New("cloud inputs changed since provisioning; use the original profile, image and SSH key")
	}
	if !destroy {
		state.Evidence, state.Image = evidence, driver.ImageID()
	}
	known := len(state.Resources)
	if !destroy {
		result.Completed = known
	}
	r.progress(fmt.Sprintf("Stack %s | %d/%d cloud steps recorded | %s", state.Owner, known, len(steps), action))
	for _, step := range steps[:known] {
		resource := state.Resources[step.Key]
		// A pending delete may already have succeeded. Delete reconciles it
		// against the same immutable ID before it can attempt another write.
		if !state.Destroying || state.Pending != step.Key {
			if err := driver.Check(ctx, step, resource, state.Owner); err != nil {
				return result, fmt.Errorf("cannot verify recorded %s: %w", step.Key, err)
			}
		}
		r.progress("Recorded: " + step.Key + " " + resource.ID)
		if ip, err := netip.ParseAddr(resource.PublicIP); err == nil {
			r.progress(step.Key + " public IP: " + ip.String())
		}
	}
	if state.Pending != "" {
		r.progress("Retry the same pending operation: " + state.Pending)
	}
	if destroy {
		r.progress(fmt.Sprintf("Remove %d recorded resources in reverse order, including their data and local kubeconfig.", known))
	}
	audit, err := OpenAudit(dir)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, audit.Close()) }()
	expires := time.Now().UTC().Add(approvalWindow)
	result.PlanID = digest(struct {
		Action, Nonce, Evidence string
		State                   stackState
		Expires                 time.Time
	}{action, rand.Text(), evidence, state, expires})
	record := func(stage string) error {
		result.Status = stage
		return audit.appendEvent(struct {
			FixEvent
			Operation string `json:"operation"`
			Completed int    `json:"completed"`
		}{FixEvent{Time: time.Now().UTC(), PlanID: result.PlanID, Stage: stage}, action, result.Completed})
	}
	stop := func(stage string, cause error) (ProvisionResult, error) {
		auditErr := record(stage)
		return result, errors.Join(cause, auditErr)
	}
	if err := record("prepared"); err != nil {
		return result, err
	}
	review, endReview := context.WithDeadline(ctx, expires)
	answer := r.confirm(review, result.PlanID)
	endReview()
	if ctx.Err() != nil {
		return stop("cancelled", ctx.Err())
	}
	if !time.Now().Before(expires) {
		return stop("expired", errors.New("cluster approval expired"))
	}
	if answer == "" || answer != result.PlanID {
		return stop("declined", errors.New("exact cluster approval required"))
	}
	if err := record("approved"); err != nil {
		return result, err
	}
	// A user can spend several minutes reviewing. Check the dependencies
	// once more before the first new create or any remote bootstrap.
	if !destroy {
		for _, step := range steps[:known] {
			if err := driver.Check(ctx, step, state.Resources[step.Key], state.Owner); err != nil {
				return stop("read_failed", fmt.Errorf("recorded %s changed during review: %w", step.Key, err))
			}
		}
	}
	configName := "kubeconfig-" + state.Owner
	kubeconfig := filepath.Join(store.dir, configName)
	state.Destroying = destroy
	if err := store.save(state); err != nil {
		return stop("state_failed", err)
	}
	for {
		n := len(state.Resources)
		if destroy && n == 0 || !destroy && n == len(steps) {
			break
		}
		if ctx.Err() != nil {
			return stop("cancelled", ctx.Err())
		}
		if destroy {
			n--
		}
		step := steps[n]
		r.progress(action + ": " + step.Key)
		if err := record("write_started"); err != nil {
			return result, err
		}
		retry := state.Pending != ""
		state.Pending = step.Key
		if err := store.save(state); err != nil {
			return stop("state_failed", err)
		}
		key := operationKey(state.Owner, action, step.Key)
		if destroy {
			if err := driver.Delete(ctx, step, state.Resources[step.Key], state.Owner, key); err != nil {
				return stop("write_uncertain", fmt.Errorf("resume teardown at %s: %w", step.Key, err))
			}
			delete(state.Resources, step.Key)
		} else {
			created, err := driver.Create(ctx, step, state.Resources, state.Owner, key)
			if err != nil || created.ID == "" {
				if !retry && errors.Is(err, source.ErrYCRejected) {
					state.Pending = ""
					if saveErr := store.save(state); saveErr != nil {
						return stop("state_failed", saveErr)
					}
					return stop("rejected", fmt.Errorf("%s: %w", step.Key, err))
				}
				return stop("write_uncertain", errors.Join(errors.New("reconcile or resume creation of "+step.Key+" with the same inputs"), err))
			}
			state.Resources[step.Key] = created
		}
		state.Pending = ""
		if err := store.save(state); err != nil {
			return stop("state_failed", err)
		}
		result.Completed++
		if !destroy {
			resource := state.Resources[step.Key]
			if err := driver.Check(ctx, step, resource, state.Owner); err != nil {
				return stop("verify_failed", fmt.Errorf("%s: %w", step.Key, err))
			}
			if ip, err := netip.ParseAddr(resource.PublicIP); err == nil {
				r.progress(step.Key + " public IP: " + ip.String())
			}
		}
		if err := record("applied"); err != nil {
			return result, err
		}
	}
	if destroy {
		if err := store.root.Remove(configName); err != nil && !errors.Is(err, os.ErrNotExist) {
			return stop("state_failed", errors.New("could not remove private kubeconfig"))
		}
		if err := store.root.Remove(journal); err != nil {
			return stop("state_failed", errStackSave)
		}
		return stop("destroyed", nil)
	}
	r.progress("Configure private cluster access and check node readiness.")
	if err := record("bootstrap_started"); err != nil {
		return result, err
	}
	if err := r.bootstrap(ctx, s, state.Resources, kubeconfig); err != nil {
		return stop("bootstrap_failed", err)
	}
	result.Kubeconfig = kubeconfig
	if err := r.verify(ctx, s, kubeconfig); err != nil {
		return stop("verify_failed", err)
	}
	return stop("verified", nil)
}
