package taskapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewProjectBoundary(t *testing.T) {
	root := t.TempDir()
	for project, signal := range map[string]string{"demo": "OOMKilled", "second": "ErrImagePull"} {
		dir := filepath.Join(root, project)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"incident.log", "followup.log"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(signal+" CANARY"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for project, want := range map[string]string{"demo": "POD003", "second": "POD002", "../second": ""} {
		v := panelInvestigation(t.Context(), root, project)
		b, _ := json.Marshal(v)
		if v.Review.Rule != want || v.Review.Model.Calls != 0 || strings.Contains(string(b), "CANARY") {
			t.Fatal(project)
		}
	}
}
