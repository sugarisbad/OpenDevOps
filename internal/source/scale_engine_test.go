package source

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEnginePatchMustMatchServerGuards(t *testing.T) {
	expected, err := scalePatch(ScaleState{"uid-1", "27", 2}, 3)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(expected)
	reordered := strings.Replace(raw, `"op":"replace","path":"/spec/replicas"`, `"path":"/spec/replicas", "op":"replace"`, 1)
	if patch, err := checkedPatch([]byte(reordered), expected); err != nil || !bytes.Equal(patch, expected) {
		t.Fatal("canonicalization failed")
	}
	for _, bad := range []string{
		"[]", raw + "{}", raw + " extra", strings.Replace(raw, `"test"`, `"replace"`, 1),
		strings.Replace(raw, "uid-1", "uid-2", 1), strings.Replace(raw, `"27"`, `27`, 1),
		strings.Replace(raw, `"value":2`, `"value":1`, 1), strings.Replace(raw, `"value":3`, `"value":4`, 1),
		strings.Replace(raw, `"value":3`, `"value":3,"private":true`, 1),
		strings.Replace(raw, `/spec/replicas`, `/metadata/name`, 1),
	} {
		if got, err := checkedPatch([]byte(bad), expected); err == nil || got != nil || strings.Contains(err.Error(), "private") {
			t.Errorf("accepted or exposed unexpected engine output: %v", err)
		}
	}
}

// Run a real saved plan with the test executable standing in for kubectl.
// No Kubernetes credentials, actual cluster, or external provider is used.
func TestLiveTerraformReview(t *testing.T) {
	exe := os.Getenv("OPENDEVOPS_TEST_TERRAFORM")
	if exe == "" {
		t.Skip("set OPENDEVOPS_TEST_TERRAFORM to run a local Terraform review")
	}
	mockScaleKubectl(t)
	t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+filepath.Dir(exe))
	clientVersion := "v1.35.0"
	t.Setenv("MOCK_CLIENT_VERSION", clientVersion)
	before := ScaleState{"secret-uid", "secret-rv", 1}
	var inputs string
	for _, scenario := range []string{"workspace", "version", "verified"} {
		t.Run(scenario, func(t *testing.T) {
			plan, err := PrepareScale(t.Context(), "terraform", scaleTarget, before, 3)
			if err != nil {
				t.Fatal(err)
			}
			dir := plan.w.dir
			defer func() {
				if err := plan.Close(); err != nil {
					t.Error(err)
				}
			}()
			e := plan.Evidence()
			if e.ToolVersion == "" || e.KubectlVersion != clientVersion || len(e.InputSHA256) != 64 || len(e.WorkspaceSHA256) != 64 || inputs != "" && inputs != e.InputSHA256 {
				t.Fatalf("nonreproducible review: %+v", e)
			}
			inputs = e.InputSHA256
			switch scenario {
			case "workspace":
				if err := os.WriteFile(filepath.Join(dir, terraformPlanFile), []byte("altered"), 0600); err != nil {
					t.Fatal(err)
				}
			case "version":
				t.Setenv("MOCK_CLIENT_VERSION", "v1.36.0")
			}
			err = plan.Execute(t.Context())
			s := plan.Scaler()
			if scenario != "verified" {
				if !errors.Is(err, ErrScaleDrift) {
					t.Fatalf("accepted drift: %v", err)
				}
				if _, err := s.Set(t.Context(), scaleTarget, before, 3); !errors.Is(err, ErrScaleDrift) {
					t.Fatal("unreviewed write allowed")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !errors.Is(plan.Execute(t.Context()), ErrScaleDrift) {
				t.Fatal("executed twice")
			}
			t.Setenv("MOCK_SCALE_RESPONSE", strings.NewReplacer("secret-rv", "next-rv", `"replicas":1`, `"replicas":3`).Replace(scaleResponse))
			if _, err := s.Set(t.Context(), scaleTarget, before, 3); err != nil {
				t.Fatal(err)
			}
		})
	}
	log, err := os.ReadFile("calls.json")
	if err != nil || bytes.Count(log, []byte(`"patch"`)) != 1 {
		t.Fatalf("%s: wrong number of writes", runtime.GOOS)
	}
}

func TestEngineWorkspaceDrift(t *testing.T) {
	mockScaleKubectl(t)
	client, err := identifyTool("kubectl")
	if err != nil {
		t.Fatal(err)
	}
	p := &ScalePlan{toolName: "kubectl", tool: client, client: client, w: scaleWorkspace{dir: t.TempDir(), exe: client.Path}}
	if err := p.w.write("inputs.json", []byte("original")); err != nil {
		t.Fatal(err)
	}
	p.evidence.WorkspaceSHA256, err = p.w.digest()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"injected.tf", "inputs.json"} {
		path := filepath.Join(p.w.dir, name)
		if err := os.WriteFile(path, []byte("modified"), 0600); err != nil {
			t.Fatal(err)
		}
		if !errors.Is(p.Execute(t.Context()), ErrScaleDrift) || p.executed {
			t.Fatal("changed workspace reached execution")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat("calls.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("modified workspace reached a subprocess")
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.w.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("private workspace left on disk")
	}
}

func TestEngineEnvironment(t *testing.T) {
	for _, key := range []string{"KUBECONFIG", "OPENAI_API_KEY", "AWS_PROFILE", "TF_CLI_CONFIG_FILE", "TF_VAR_count", "TF_CLI_ARGS", "ANSIBLE_CONFIG", "ANSIBLE_CALLBACK_PLUGINS", "PYTHONPATH", "SSH_AUTH_SOCK"} {
		t.Setenv(key, "private-sentinel")
	}
	w := scaleWorkspace{dir: t.TempDir()}
	env := strings.Join(w.env(), "\n")
	if strings.Contains(env, "private-sentinel") || !strings.Contains(env, "HOME="+w.dir) || !strings.Contains(env, "CHECKPOINT_DISABLE=1") {
		t.Fatal("unexpected engine environment")
	}
}
