package taskapi

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestSignedPlanClaim(t *testing.T) {
	reviewer := strings.Repeat("e", 64)
	config := "demo operator " + digest(operator) + " alice\ndemo approver " + digest(reviewer) + " bob\ndemo runner " + digest(runner) + " bot"
	plan := []byte(deploymentFixture("sha256:" + digest("manifest")))
	state := deploymentFixture("sha256:" + digest("previous"))
	h, e := PlanFingerprint("demo", "lab", digest(state), plan)
	if e != nil {
		t.Fatal(e)
	}
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	der, _ := x509.MarshalPKIXPublicKey(pub)
	priv, _ := x509.MarshalPKCS8PrivateKey(key)
	for _, change := range []string{"artifact", "expected.json", "trusted.pem", "signed.json", "state", "commit", "target", "plan.json", "drift", "revoke", "expiry", "ok"} {
		t.Run(change, func(t *testing.T) {
			s, e := New("localhost", false, strings.NewReader(config))
			if e != nil {
				t.Fatal(e)
			}
			root := t.TempDir()
			j, e := s.attach(filepath.Join(root, "audit"), true)
			if e != nil {
				t.Fatal(e)
			}
			defer j.close()
			p := s.projects["demo"]
			p.buildRoot = root
			dir := filepath.Join(root, "demo")
			if os.MkdirAll(filepath.Join(dir, "used"), 0700) != nil {
				t.Fatal("dir")
			}
			write := func(name, value string) string {
				path := filepath.Join(dir, name)
				if e := os.WriteFile(path, []byte(value), 0600); e != nil {
					t.Fatal(e)
				}
				return path
			}
			job := `{"provider":"github","issuer":"test","project":"demo/app","workflow":"ci.yml","run":"123","sha":"` + strings.Repeat("a", 40) + `"}`
			write("expected.json", strings.TrimSuffix(job, "}")+`,"digest":"sha256:`+digest("manifest")+`"}`)
			write("trusted.pem", string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))
			var signed bytes.Buffer
			if source.SignBuild(write("job", job), write("artifact", "manifest"), bytes.NewReader(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv})), &signed) != nil {
				t.Fatal("sign")
			}
			write("signed.json", signed.String())
			write("commit", strings.Repeat("a", 40))
			testProxy(t, dir, state)
			write("state", state)
			write("state.sha256", digest(state))
			write("plan.json", string(plan))
			write("plan.sha256", digest(string(plan)))
			write("target", "lab")
			body := `["iac-plan","` + h + `"]`
			var task Task
			if json.Unmarshal([]byte(call(t, s, operator, "submit", body, 200)), &task) != nil || task.Proof == nil {
				t.Fatal("missing proof", task.Refusal)
			}
			approve := func(v string) string { return `["` + task.ID + `","iac-plan","` + v + `","alice"]` }
			call(t, s, reviewer, "approve", approve(h), 409)
			call(t, s, reviewer, "approve", approve(task.Proof.Binding), 200)
			switch change {
			case "revoke":
				call(t, s, operator, "revoke", "[]", 204)
				call(t, s, runner, "claim", body, 403)
			case "expiry":
				p.tasks[0].Deadline = time.Now().Add(-time.Second)
				call(t, s, runner, "claim", body, 204)
			case "ok":
				call(t, s, runner, "claim", body, 200)
				call(t, s, runner, "claim", body, 204)
			default:
				write(change, "changed")
				call(t, s, runner, "claim", body, 409)
				if p.tasks[0].State != "cancelled" || p.tasks[0].Refusal == "" {
					t.Fatal("active after drift")
				}
				call(t, s, runner, "claim", body, 204)
			}
		})
	}
}
