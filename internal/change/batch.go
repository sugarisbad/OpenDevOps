package change

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"io"
	"strings"
	"time"
)

type batchEdit struct {
	Path   string
	Line   int
	Digest string
	Port   int
}

func (rnr FixRunner) Batch(ctx context.Context, repo, base, sha, destination string, in io.Reader) (FixResult, error) {
	if repo == "" || len(sha) != 40 {
		return FixResult{}, errors.New("missing root or full SHA")
	}
	root, err := filepath.Abs(repo)
	if err != nil {
		return FixResult{}, errors.New("invalid root")
	}
	if rnr.read == nil {
		rnr.read = source.ReadFixSnapshot
	}
	if rnr.now == nil {
		rnr.now = time.Now
	}
	if destination != "" {
		if _, ok := rnr.GitHub.(batchPublisher); !ok || rnr.Record == nil || rnr.Confirm == nil || source.ValidateFixRepo(destination) != nil {
			return FixResult{}, errors.New("invalid batch publication settings")
		}
	}
	bad := errors.New("expected 2-8 distinct edits with path, line and either digest or port")
	r := &io.LimitedReader{R: in, N: 16385}
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var edits []batchEdit
	if dec.Decode(&edits) != nil || dec.Decode(new(any)) != io.EOF || r.N == 0 || len(edits) < 2 || len(edits) > 8 {
		return FixResult{}, bad
	}
	stale := errors.New("base changed: review a fresh commit before retrying")
	var files []source.PatchFile
	var diff strings.Builder
	for _, e := range edits {
		if (e.Digest == "") == (e.Port == 0) {
			return FixResult{}, bad
		}
		if e.Digest != "" && analysis.ValidatePin(e.Path, e.Line, e.Digest) != nil {
			return FixResult{}, bad
		}
		snap, err := rnr.read(ctx, root, base, e.Path)
		if err != nil {
			return FixResult{}, err
		}
		if snap.Commit != sha {
			return FixResult{}, stale
		}
		f := source.PatchFile{Path: e.Path, Original: snap.Content}
		if e.Digest != "" {
			f.Updated, f.Diff, err = analysis.PinImage(e.Path, e.Line, e.Digest, snap.Content)
		} else {
			f.Updated, f.Diff, err = analysis.RepairReadiness(e.Path, e.Line, e.Port, snap.Content)
		}
		if err != nil {
			return FixResult{}, err
		}
		files = append(files, f)
		diff.WriteString(f.Diff)
	}
	if err := source.TestBatch(ctx, files); err != nil {
		return FixResult{}, err
	}
	last, err := rnr.read(ctx, root, base, files[0].Path)
	if err != nil || last.Commit != sha {
		return FixResult{}, stale
	}
	result := FixResult{FixProposal: FixProposal{FixRequest: FixRequest{Repo: root, Base: base, File: files[0].Path, Destination: destination}, BaseSHA: sha, Diff: diff.String(), Tests: "passed"}, Status: "tested"}
	if destination == "" {
		return result, nil
	}
	size := 0
	for _, file := range files {
		size += len(file.Updated)
	}
	if size > source.MaxFixPublishBytes {
		return FixResult{}, errors.New("batch exceeds publication limit")
	}
	return rnr.publish(ctx, result, last, files, "")
}
