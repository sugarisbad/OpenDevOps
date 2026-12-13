package change

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/config"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

type DeliveryResult struct {
	Status  string            `json:"status"`
	PlanID  string            `json:"plan_id,omitempty"`
	Commit  string            `json:"commit,omitempty"`
	Runtime string            `json:"runtime,omitempty"`
	Files   map[string]string `json:"files,omitempty"`
}

type deliveryReview struct {
	result    *DeliveryResult
	audit     *Audit
	operation string
}

func (r deliveryReview) record(stage string) error {
	r.result.Status = stage
	return r.audit.appendEvent(struct {
		FixEvent
		Operation string `json:"operation"`
	}{FixEvent{Time: time.Now().UTC(), PlanID: r.result.PlanID, Stage: stage}, r.operation})
}

func (r deliveryReview) stop(stage string, cause error) error {
	return errors.Join(cause, r.record(stage))
}

func (r deliveryReview) approve(ctx context.Context, inputs any, confirm func(context.Context, string) string) error {
	expires := time.Now().UTC().Add(approvalWindow)
	r.result.PlanID = digest([]any{r.operation, rand.Text(), expires, inputs})
	if !auditPlanID.MatchString(r.result.PlanID) || confirm == nil {
		return errors.New("invalid delivery approval")
	}
	if err := r.record("prepared"); err != nil {
		return err
	}
	review, end := context.WithDeadline(ctx, expires)
	answer := confirm(review, r.result.PlanID)
	end()
	if ctx.Err() != nil {
		return r.stop("cancelled", ctx.Err())
	}
	if !time.Now().Before(expires) {
		return r.stop("expired", errors.New("delivery approval expired"))
	}
	if answer != r.result.PlanID {
		return r.stop("declined", errors.New("exact delivery approval required"))
	}
	return r.record("approved")
}

func deliveryFiles(s source.DeliverySpec, p source.DeliveryProject) (map[string]string, error) {
	files := map[string]string{}
	for _, render := range []func(source.DeliverySpec, source.DeliveryProject) (map[string]string, error){
		source.DeliveryBuild, source.DeliveryCI,
		func(s source.DeliverySpec, _ source.DeliveryProject) (map[string]string, error) {
			return source.DeliveryDeploy(s)
		},
	} {
		part, err := render(s, p)
		if err != nil {
			return nil, err
		}
		for name, content := range part {
			_, duplicate := files[name]
			if duplicate || !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:") ||
				!filepath.IsLocal(filepath.FromSlash(name)) || content == "" || len(content) > 128<<10 {
				return nil, errors.New("invalid delivery bundle")
			}
			files[name] = content
		}
	}
	return files, nil
}

// Hold the destination parent open throughout review. Neither export nor
// recovery ever overwrites a file, removes partial output or checks out code.
func deliveryParent(s source.DeliverySpec) (*os.Root, error) {
	invalid := errors.New("choose a new output directory outside the checkout with an existing local parent")
	parent, err := filepath.EvalSymlinks(filepath.Dir(s.Output))
	if err != nil {
		return nil, invalid
	}
	repo, err := os.Stat(s.Repo)
	if err != nil || !repo.IsDir() {
		return nil, invalid
	}
	for dir := parent; ; dir = filepath.Dir(dir) {
		fi, err := os.Stat(dir)
		if err != nil || os.SameFile(repo, fi) {
			return nil, invalid
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return newBundleParent(parent, filepath.Base(s.Output))
}

func newBundleParent(parent, base string) (*os.Root, error) {
	invalid := errors.New("choose a new output directory with an existing local parent")
	root, err := os.OpenRoot(parent)
	if err != nil {
		return nil, invalid
	}
	if _, err := root.Lstat(base); !errors.Is(err, os.ErrNotExist) {
		root.Close()
		return nil, invalid
	}
	return root, nil
}

func exportDelivery(ctx context.Context, parent *os.Root, base string, files map[string]string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := parent.Mkdir(base, 0700); err != nil {
		return errors.New("cannot create the new output directory")
	}
	root, err := parent.OpenRoot(base)
	if err != nil {
		return errors.New("cannot open the new output directory")
	}
	defer root.Close()
	failed := errors.New("bundle incomplete; inspect the partial directory and choose a new output path")
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := ctx.Err(); err != nil {
			return errors.Join(failed, err)
		}
		if dir := path.Dir(name); dir != "." {
			if err := root.MkdirAll(filepath.FromSlash(dir), 0700); err != nil {
				return failed
			}
		}
		local := filepath.FromSlash(name)
		f, err := root.OpenFile(local, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return failed
		}
		_, err = f.WriteString(files[name])
		if err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err != nil || closeErr != nil {
			return failed
		}
		data, err := root.ReadFile(local)
		if err != nil || string(data) != files[name] {
			return failed
		}
	}
	return nil
}

func Delivery(ctx context.Context, s source.DeliverySpec, confirm func(context.Context, string) string, progress func(string)) (result DeliveryResult, err error) {
	result.Status = "invalid"
	if err := s.Validate(); err != nil {
		return result, err
	}
	if progress == nil || confirm == nil {
		return result, errors.New("missing delivery review")
	}
	result.Status = "read_failed"
	project, err := source.InspectDelivery(ctx, s)
	if err != nil {
		return result, err
	}
	result.Commit, result.Runtime = project.Commit, project.Runtime
	result.Files, err = deliveryFiles(s, project)
	if err != nil {
		return result, err
	}
	parent, err := deliveryParent(s)
	if err != nil {
		return result, err
	}
	defer parent.Close()
	progress(fmt.Sprintf("Commit %s | %s | %s | output %q", project.Commit, project.Runtime, project.Entry, s.Output))
	return reviewBundle(ctx, parent, s.Output, "delivery-export", result, []any{s, s.Repo, s.Output, project},
		"Write only this local review bundle. No build, push, CI activation or cluster changes.",
		confirm, progress, func() error {
			current, err := source.InspectDelivery(ctx, s)
			if err != nil || current != project {
				return errors.New("delivery source changed during review")
			}
			return nil
		})
}

func Infra(ctx context.Context, s source.InfraSpec, confirm func(context.Context, string) string, progress func(string)) (DeliveryResult, error) {
	r := DeliveryResult{Status: "invalid"}
	if confirm == nil || progress == nil {
		return r, errors.New("missing project review")
	}
	files, err := s.Files()
	if err != nil {
		return r, err
	}
	r.Files, r.Status = files, "read_failed"
	parent, err := newBundleParent(filepath.Dir(s.Output), filepath.Base(s.Output))
	if err != nil {
		return r, err
	}
	defer parent.Close()
	progress(fmt.Sprintf("New project %q | %s %s | %s", s.Output, s.Cloud, s.Mode, s.Estimate()))
	return reviewBundle(ctx, parent, s.Output, "infra-export", r, s,
		"Write only this local project. Terraform planning, paid deployment and teardown require separate operator actions.",
		confirm, progress, nil)
}

func reviewBundle(ctx context.Context, parent *os.Root, output, operation string, r0 DeliveryResult, inputs any, notice string,
	confirm func(context.Context, string) string, progress func(string), recheck func() error) (result DeliveryResult, err error) {
	result = r0
	for _, name := range slices.Sorted(maps.Keys(result.Files)) {
		progress("--- " + name)
		for _, line := range strings.Split(result.Files[name], "\n") {
			progress(line)
		}
	}
	progress(notice)
	cfg, err := config.Path()
	if err != nil {
		return result, err
	}
	audit, err := OpenAudit(filepath.Dir(cfg))
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, audit.Close()) }()
	r := deliveryReview{&result, audit, operation}
	if err := r.approve(ctx, []any{inputs, output, result.Files}, confirm); err != nil {
		return result, err
	}
	if recheck != nil {
		if err := recheck(); err != nil {
			err = r.stop("stale", err)
			return result, err
		}
	}
	if err := r.record("write_started"); err != nil {
		return result, err
	}
	if err := exportDelivery(ctx, parent, filepath.Base(output), result.Files); err != nil {
		err = r.stop("write_failed", err)
		return result, err
	}
	err = r.record("exported")
	return result, err
}
