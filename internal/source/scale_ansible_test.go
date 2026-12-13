package source

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnsiblePatch(t *testing.T) {
	const patch = `[{"op": "test", "path": "/metadata/resourceVersion", "value": "0042"}]`
	payload := base64.StdEncoding.EncodeToString([]byte(patch))
	check := `ok: [localhost] => {"msg": "OPENDEVOPS_SCALE_PATCH:check:` + payload + `"}`
	execute := "ok: [localhost] => {\r\n    \"msg\": \"OPENDEVOPS_SCALE_PATCH:execute:" + payload + "\"\r\n}"
	for mode, output := range map[bool]string{true: check, false: execute} {
		raw := []byte("TASK [Validate scale preconditions] ***\nok: [localhost]\n\nTASK [Return the patch] ***\n" + output + "\r\nPLAY RECAP ***\n")
		if got, err := ansiblePatch(raw, mode); err != nil || string(got) != patch {
			t.Fatalf("check=%t: %q, %v", mode, got, err)
		}
		if got, err := ansiblePatch(raw, !mode); err == nil || got != nil {
			t.Errorf("accepted output from the wrong run mode: %s", got)
		}
	}
	for _, invalid := range []string{
		"ok: [localhost]",
		check + "\n" + check,
		execute + "\n" + check,
		strings.Replace(check, "localhost", "remote", 1),
		strings.Replace(check, "ok:", "failed:", 1),
		strings.Replace(check, payload, "secret===", 1),
		strings.Replace(check, payload, base64.StdEncoding.EncodeToString([]byte(`[{"secret":`)), 1),
		strings.Replace(check, payload, base64.StdEncoding.EncodeToString([]byte(`{"secret":true}`)), 1),
	} {
		got, err := ansiblePatch([]byte(invalid), true)
		if !errors.Is(err, errEngine) || got != nil {
			t.Errorf("expected a redacted failure, got %q, %v", got, err)
		}
	}
}

func TestAnsibleRejectsUnsafeScaleVarsBeforeWrite(t *testing.T) {
	w := &scaleWorkspace{dir: t.TempDir()}
	for _, value := range []string{"", "{{ 7 * 7 }}", "{% raw %}", `uid"`, "rv\n", "a b", "ü", strings.Repeat("x", 257)} {
		for _, before := range []ScaleState{{value, "0042", 1}, {"uid", value, 1}} {
			if got, err := ansiblePrepare(t.Context(), w, before, 2); !errors.Is(err, errEngine) || got != nil {
				t.Fatalf("accepted unsafe input: %q", value)
			}
		}
	}
	if files, err := os.ReadDir(w.dir); err != nil || len(files) != 0 {
		t.Fatalf("unsafe input reached workspace: %v, %v", files, err)
	}
}

func TestAnsibleScalePlaybook(t *testing.T) {
	exe := os.Getenv("OPENDEVOPS_TEST_ANSIBLE")
	if exe == "" {
		t.Skip("set OPENDEVOPS_TEST_ANSIBLE to an absolute ansible-playbook executable path")
	}
	if !filepath.IsAbs(exe) {
		t.Fatal("OPENDEVOPS_TEST_ANSIBLE must be an absolute path")
	}
	workspace := func() *scaleWorkspace {
		t.Helper()
		w := &scaleWorkspace{dir: t.TempDir(), exe: exe, engine: "ansible"}
		if err := w.write("ansible.cfg", []byte(ansibleConfig)); err != nil {
			t.Fatal(err)
		}
		return w
	}
	before := ScaleState{UID: "uid-12", ResourceVersion: "0042", Replicas: 1}
	want, err := scalePatch(before, 100)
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
	w := workspace()
	check(ansiblePrepare(t.Context(), w, before, 100))
	check(ansibleExecute(t.Context(), w))
	if _, err := ansiblePrepare(t.Context(), workspace(), before, before.Replicas); err == nil {
		t.Fatal("check mode did not reject unchanged replica count")
	}
}
