package source

import (
	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
	"strings"
	"testing"
)

func TestBatchMutation(t *testing.T) {
	gh, req := fakeFixGitHub(t, ghCommitReply)
	var files []PatchFile
	for _, path := range []string{"Dockerfile", "api/Dockerfile"} {
		old := "FROM alpine:latest\n"
		next, diff, err := analysis.PinImage(path, 1, "sha256:"+strings.Repeat("a", 64), old)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, PatchFile{path, old, next, diff})
	}
	sha, err := gh.CommitBatch(t.Context(), "REF", ghTestBase, files)
	if err != nil || sha != ghTestHead || req.Variables["path1"] != "api/Dockerfile" || req.Variables["expected"] != ghTestBase || strings.Contains(req.Query, "Dockerfile") || strings.Count(req.Query, "createCommitOnBranch") != 1 {
		t.Fatal(err)
	}
}
func TestBatchChecks(t *testing.T) {
	for _, state := range []string{"SUCCESS", "PENDING", "FAILURE", "NEW"} {
		gh, _ := fakeFixGitHub(t, `{"data":{"repository":{"object":{"oid":"`+ghTestHead+`","statusCheckRollup":{"state":"`+state+`"}}}}}`)
		got, err := gh.Checks(t.Context(), ghTestRepo, ghTestHead)
		if err != nil || state == "NEW" && got != "UNKNOWN" || state != "NEW" && got != state {
			t.Fatal(got, err)
		}
	}
	gh, _ := fakeFixGitHub(t, ghInspectReply)
	if _, err := gh.Checks(t.Context(), ghTestRepo, ghTestHead); err == nil {
		t.Fatal("missing commit")
	}
}
