package change

import (
	"context"
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"strings"
	"testing"
)

type fakeBatch struct{ *fakePublisher }

func (g fakeBatch) CommitBatch(ctx context.Context, id, head string, files []source.PatchFile) (string, error) {
	if len(files) != 2 || files[1].Path != "api/Dockerfile" || files[1].Updated != files[0].Updated {
		g.t.Fatal("incomplete batch")
	}
	return g.CommitPin(ctx, id, head, files[0].Path, files[0].Updated)
}
func TestBatchApproval(t *testing.T) {
	for mode, count := range map[string]int{"deny": 0, "base drift": 0, "commit race": 2, "late drift": 2, "approved": 3} {
		g := &fakePublisher{t: t, mode: mode, refs: source.FixRefs{RepoID: "R", Base: pinSnapshot.Commit}}
		r := pinRunner(g)
		r.GitHub = fakeBatch{g}
		r.Confirm = func(_ context.Context, p FixReview) string {
			if strings.Count(p.Diff, "diff --git") != 2 {
				t.Fatal("partial review")
			}
			if mode == "deny" {
				return ""
			}
			return p.ID()
		}
		input := strings.ReplaceAll(`[{"path":"Dockerfile","line":1,"digest":"DIGEST"},{"path":"api/Dockerfile","line":1,"digest":"DIGEST"}]`, "DIGEST", pinRequest.Digest)
		res, err := r.Batch(t.Context(), ".", "main", pinSnapshot.Commit, pinRequest.Destination, strings.NewReader(input))
		if len(g.writes) != count || (err == nil) != (mode == "approved") {
			t.Fatal(mode, res.Status, err, g.writes)
		}
	}
}
