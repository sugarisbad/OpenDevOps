package change

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

// FixRequest selects a committed file. Destination is empty for local testing.
type FixRequest struct {
	Repo        string `json:"repo"`
	Base        string `json:"base"`
	File        string `json:"file"`
	Line        int    `json:"line"`
	Digest      string `json:"digest"`
	Destination string `json:"destination,omitempty"`
}

func (r FixRequest) Validate() error {
	if r.Repo == "" {
		return errors.New("supply --repo with the local repository root")
	}
	if err := source.ValidateFixBase(r.Base); err != nil {
		return err
	}
	if r.Destination != "" {
		if err := source.ValidateFixRepo(r.Destination); err != nil {
			return err
		}
	}
	return analysis.ValidatePin(r.File, r.Line, r.Digest)
}

type FixProposal struct {
	FixRequest
	BaseSHA string `json:"base_sha"`
	Diff    string `json:"diff"`
	Tests   string `json:"tests"`
}

type FixResult struct {
	FixProposal
	Status      string `json:"status"`
	Branch      string `json:"branch,omitempty"`
	PlanID      string `json:"plan_id,omitempty"`
	Commit      string `json:"commit,omitempty"`
	PullRequest int    `json:"pull_request,omitempty"`
}

type FixReview struct {
	FixProposal
	Branch  string
	RepoID  string
	Expires time.Time
}

func (p FixReview) ID() string {
	data, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	hash := sha256.Sum256(append([]byte("pin-image:v1:create-branch-commit-draft\n"), data...))
	return hex.EncodeToString(hash[:])
}

type FixPublisher interface {
	Inspect(context.Context, string, string, string) (source.FixRefs, error)
	CreateBranch(context.Context, string, string, string) (string, error)
	CommitPin(context.Context, string, string, string, string) (string, error)
	Draft(context.Context, string, string, string, string, string) (int, error)
}

type FixRunner struct {
	GitHub  FixPublisher
	Confirm func(context.Context, FixReview) string
	Record  func(FixEvent) error
	now     func() time.Time
	read    func(context.Context, string, string, string) (source.FixSnapshot, error)
	test    func(context.Context, string, string, string, string) error
}

// Run builds a proposal from Git objects. Neither the patch nor approval can
// be loaded from a report, model response or caller-supplied plan.
func (r FixRunner) Run(ctx context.Context, req FixRequest) (FixResult, error) {
	if err := req.Validate(); err != nil {
		return FixResult{}, err
	}
	root, err := filepath.Abs(req.Repo)
	if err != nil {
		return FixResult{}, errors.New("cannot resolve repository root")
	}
	req.Repo = root
	if r.now == nil {
		r.now = time.Now
	}
	if r.read == nil {
		r.read = source.ReadFixSnapshot
	}
	if r.test == nil {
		r.test = source.TestFixPatch
	}
	snapshot, err := r.read(ctx, root, req.Base, req.File)
	if err != nil {
		return FixResult{}, err
	}
	updated, diff, err := analysis.PinImage(req.File, req.Line, req.Digest, snapshot.Content)
	if err != nil {
		return FixResult{}, err
	}
	proposal := FixProposal{FixRequest: req, BaseSHA: snapshot.Commit, Diff: diff, Tests: "failed"}
	result := FixResult{FixProposal: proposal, Status: "test_failed"}
	if err := r.test(ctx, req.File, snapshot.Content, updated, diff); err != nil {
		return result, errors.New("isolated patch test failed; nothing published")
	}
	result.Tests = "passed"
	result.Status = "tested"
	if req.Destination == "" {
		return result, nil
	}
	if len(updated) > source.MaxFixPublishBytes {
		return result, errors.New("tested file exceeds the 1 MiB publication limit; nothing published")
	}

	return r.publish(ctx, result, snapshot, nil, updated)
}

type batchPublisher interface {
	CommitBatch(context.Context, string, string, []source.PatchFile) (string, error)
}

func (r FixRunner) publish(ctx context.Context, result FixResult, snapshot source.FixSnapshot, files []source.PatchFile, updated string) (FixResult, error) {
	req := result.FixRequest
	root := req.Repo
	// A random create-only branch is also the single-use review nonce.
	var nonce [16]byte
	rand.Read(nonce[:])
	result.Branch = "opendevops/pin-" + hex.EncodeToString(nonce[:])
	inspect := func() (source.FixRefs, error) {
		return r.GitHub.Inspect(ctx, req.Destination, req.Base, result.Branch)
	}
	refs, err := inspect()
	if err != nil {
		result.Status = "read_failed"
		return result, errors.New("cannot inspect GitHub repository; check GH_TOKEN, repository and base branch")
	}
	if refs.RepoID == "" || refs.Base != snapshot.Commit || refs.Head != "" || refs.HeadID != "" {
		result.Status = "stale"
		return result, errors.New("GitHub base differs from local commit or proposed branch already exists")
	}
	review := FixReview{FixProposal: result.FixProposal, Branch: result.Branch, RepoID: refs.RepoID, Expires: r.now().UTC().Add(approvalWindow)}
	result.PlanID = review.ID()
	record := func(stage string) error {
		result.Status = stage
		return r.Record(FixEvent{Time: r.now().UTC(), PlanID: result.PlanID, Stage: stage})
	}
	stop := func(stage, reason string) (FixResult, error) {
		err := record(stage)
		return result, errors.Join(errors.New(reason), err)
	}
	if err := record("prepared"); err != nil {
		return result, err
	}
	prompt, cancel := context.WithTimeout(ctx, approvalWindow)
	answer := r.Confirm(prompt, review)
	timedOut := prompt.Err() == context.DeadlineExceeded
	cancel()
	if ctx.Err() != nil {
		return stop("cancelled", "publication cancelled")
	}
	if timedOut || !r.now().Before(review.Expires) {
		return stop("expired", "approval expired")
	}
	if result.PlanID == "" || answer != result.PlanID {
		return stop("declined", "exact approval required; nothing published")
	}
	if err := record("approved"); err != nil {
		return result, err
	}

	// Check both sides before each mutation. A stopped multi-step publication
	// can leave a branch behind. Never delete or retry an uncertain write.
	guard := func(head, refID, stage string) error {
		fail := func(status, reason string) error {
			return errors.Join(errors.New(reason), record(status))
		}
		if ctx.Err() != nil {
			return fail("cancelled", "publication cancelled")
		}
		local, err := r.read(ctx, root, req.Base, req.File)
		if err != nil || local != snapshot {
			return fail("stale", "local base changed or became unavailable; publication stopped")
		}
		current, err := inspect()
		if err != nil {
			return fail("read_failed", "cannot recheck GitHub refs; publication stopped")
		}
		if current.RepoID != refs.RepoID || current.Base != snapshot.Commit || current.Head != head || current.HeadID != refID {
			return fail("stale", "GitHub repository or branches changed; publication stopped")
		}
		if err := record(stage); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return fail("cancelled", "publication cancelled")
		}
		if !r.now().Before(review.Expires) {
			return fail("expired", "approval expired; publication stopped")
		}
		return nil
	}
	if err := guard("", "", "branch_started"); err != nil {
		return result, err
	}
	refID, err := r.GitHub.CreateBranch(ctx, refs.RepoID, result.Branch, snapshot.Commit)
	if err != nil || refID == "" {
		return stop("branch_uncertain", "cannot confirm new branch; inspect GitHub before retrying")
	}
	if err := record("branch_created"); err != nil {
		return result, err
	}
	if err := guard(snapshot.Commit, refID, "commit_started"); err != nil {
		return result, err
	}
	var sha string
	if len(files) > 0 {
		sha, err = r.GitHub.(batchPublisher).CommitBatch(ctx, refID, snapshot.Commit, files)
	} else {
		sha, err = r.GitHub.CommitPin(ctx, refID, snapshot.Commit, req.File, updated)
	}
	if err != nil || sha == "" || sha == snapshot.Commit {
		return stop("commit_uncertain", "cannot confirm commit; inspect the branch before retrying")
	}
	result.Commit = sha
	if err := record("committed"); err != nil {
		return result, err
	}
	if err := guard(sha, refID, "draft_started"); err != nil {
		return result, err
	}
	number, err := r.GitHub.Draft(ctx, refs.RepoID, req.Base, result.Branch, snapshot.Commit, sha)
	if err != nil || number <= 0 {
		return stop("draft_uncertain", "cannot confirm draft and reviewed commits; inspect GitHub before retrying")
	}
	result.PullRequest = number
	err = record("draft_created")
	return result, err
}
