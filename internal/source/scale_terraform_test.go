package source

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTerraformPlannedPatch(t *testing.T) {
	const patch = `[{"op":"test","path":"/metadata/uid","value":"example"}]`
	const values = `"planned_values":{"outputs":{"patch":{"value":` + patch + `}}}`
	for _, raw := range []string{`{` + values + `}`, `{"resource_changes":[],` + values + `}`} {
		got, err := terraformPlannedPatch([]byte(raw))
		if err != nil || string(got) != patch {
			t.Fatalf("planned patch: %s, %v", got, err)
		}
	}
	for _, raw := range []string{
		`{`,
		`{"resource_changes":[{"change":{"actions":["create"]}}],` + values + `}`,
		`{"action_invocations":[{}],` + values + `}`,
		`{"planned_values":{"outputs":{}}}`,
		`{"planned_values":{"outputs":{"patch":{"value":null}}}}`,
		`{"planned_values":{"outputs":{"patch":{"value":"[]"}}}}`,
		`{"planned_values":{"outputs":{"patch":{"value":[]}, "other":{}}}}`,
	} {
		if got, err := terraformPlannedPatch([]byte(raw)); err == nil || got != nil {
			t.Errorf("accepted unexpected plan: %s", raw)
		}
	}
}

func TestTerraformSavedScalePlan(t *testing.T) {
	exe := os.Getenv("OPENDEVOPS_TEST_TERRAFORM")
	if exe == "" {
		t.Skip("set OPENDEVOPS_TEST_TERRAFORM to an absolute Terraform executable path")
	}
	if !filepath.IsAbs(exe) {
		t.Fatal("OPENDEVOPS_TEST_TERRAFORM must be an absolute path")
	}
	w := &scaleWorkspace{dir: t.TempDir(), exe: exe, engine: "terraform"}
	before := ScaleState{UID: `uid-${1+2}"\`, ResourceVersion: `0042%{if false}`, Replicas: 3}
	want, err := scalePatch(before, 1)
	if err != nil {
		t.Fatal(err)
	}
	check := func(raw []byte, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := checkedPatch(raw, want); err != nil {
			t.Fatalf("unexpected scale patch: %s", raw)
		}
	}
	check(terraformPrepare(t.Context(), w, before, 1))
	if _, err := os.Stat(filepath.Join(w.dir, "terraform.tfstate")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected state before apply")
	}
	// Applying the saved plan must not need to reread the input variables.
	if err := os.Remove(filepath.Join(w.dir, "scale.tfvars.json")); err != nil {
		t.Fatal(err)
	}
	check(terraformExecute(t.Context(), w))
}
