package source

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

const buildDomain = "opendevops.build.v1\x00"

var invalidBuild = errors.New("invalid build evidence or key")
var buildLabel = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.:/@-]{0,199}$`)
var buildSHA = regexp.MustCompile("^[a-f0-9]{40}$")
var buildDigest = regexp.MustCompile("^sha256:[a-f0-9]{64}$")

type buildTarget struct {
	Provider string `json:"provider"`
	Project  string `json:"project"`
	Workflow string `json:"workflow"`
	Run      string `json:"run"`
	SHA      string `json:"sha"`
	Issuer   string `json:"issuer"`
	Digest   string `json:"digest"`
}
type buildStatement struct {
	buildTarget
	Issued int64 `json:"issued"`
}
type signedBuild struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

func (t buildTarget) valid() bool {
	switch t.Provider {
	case "github", "gitverse", "sourcecraft", "gitflic":
	default:
		return false
	}
	return buildLabel.MatchString(t.Project) && buildLabel.MatchString(t.Issuer) && fleetKey.MatchString(t.Run) &&
		(buildLabel.MatchString(t.Workflow) || t.Provider == "gitflic" && t.Workflow == "") && buildSHA.MatchString(t.SHA) && buildDigest.MatchString(t.Digest)
}

func buildJSON(b []byte, dst any) bool {
	if len(b) > 8192 || !analysis.UniqueJSON(b) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(dst) == nil
}
func buildFile(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, invalidBuild
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > 8192 {
		return nil, invalidBuild
	}
	return io.ReadAll(io.LimitReader(f, 8193))
}

// SignBuild reads a PKCS#8 key from the protected job's stdin only.
func SignBuild(target, artifact string, in io.Reader, out io.Writer) error {
	var t buildTarget
	raw, e := buildFile(target)
	if e != nil || !buildJSON(raw, &t) || t.Digest != "" {
		return invalidBuild
	}
	f, e := os.Open(artifact)
	if e != nil {
		return invalidBuild
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > 1<<30 {
		return invalidBuild
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, st.Size()+1))
	if e != nil || n != st.Size() {
		return invalidBuild
	}
	t.Digest = "sha256:" + hex.EncodeToString(h.Sum(nil))
	if !t.valid() {
		return invalidBuild
	}
	key, e := io.ReadAll(io.LimitReader(in, 8193))
	defer clear(key)
	if e != nil || len(key) > 8192 {
		return invalidBuild
	}
	block, rest := pem.Decode(key)
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return invalidBuild
	}
	defer clear(block.Bytes)
	k, e := x509.ParsePKCS8PrivateKey(block.Bytes)
	priv, ok := k.(ed25519.PrivateKey)
	if e != nil || !ok {
		return invalidBuild
	}
	defer clear(priv)
	msg, _ := json.Marshal(buildStatement{t, time.Now().Unix()})
	return json.NewEncoder(out).Encode(signedBuild{msg, ed25519.Sign(priv, append([]byte(buildDomain), msg...))})
}

// VerifyBuild consumes one trusted run in a verifier-owned directory. An optional
// release snapshot must agree with the signed identity before consuming it.
func VerifyBuild(policy, pub, record, dir string, release []byte) analysis.RegionalCheck {
	return verifyRecord(policy, pub, record, dir, release, nil, true)
}

type CheckedBuild struct {
	buildTarget
	Issued int64  `json:"issued"`
	Key    string `json:"key"`
}

// CheckTaskBuild reuses the offline verifier. Only a matching claim consumes the run.
func CheckTaskBuild(dir string, accept func(CheckedBuild) bool, consume bool) string {
	if accept == nil {
		return "invalid_policy"
	}
	return verifyRecord(filepath.Join(dir, "expected.json"), filepath.Join(dir, "trusted.pem"), filepath.Join(dir, "signed.json"), filepath.Join(dir, "used"), nil, accept, consume).State
}

func verifyRecord(policy, pub, record, dir string, release []byte, accept func(CheckedBuild) bool, consume bool) analysis.RegionalCheck {
	result := func(state string) analysis.RegionalCheck { return check("build.provenance", state) }
	var expected buildTarget
	var envelope signedBuild
	var s buildStatement
	p, e := buildFile(policy)
	if e != nil || !buildJSON(p, &expected) || !expected.valid() {
		return result("invalid_policy")
	}
	k, e := buildFile(pub)
	if e != nil {
		return result("invalid_key")
	}
	block, rest := pem.Decode(k)
	if block == nil || block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return result("invalid_key")
	}
	parsed, e := x509.ParsePKIXPublicKey(block.Bytes)
	key, ok := parsed.(ed25519.PublicKey)
	if e != nil || !ok {
		return result("invalid_key")
	}
	r, e := buildFile(record)
	if e != nil || !buildJSON(r, &envelope) || !ed25519.Verify(key, append([]byte(buildDomain), envelope.Payload...), envelope.Signature) {
		return result("invalid_signature")
	}
	if !buildJSON(envelope.Payload, &s) || s.buildTarget != expected {
		return result("scope_mismatch")
	}
	now := time.Now().Unix()
	if s.Issued > now || s.Issued < now-3600 {
		return result("expired")
	}
	if release != nil {
		var x releaseExport
		if json.Unmarshal(release, &x) != nil {
			return result("invalid_response")
		}
		b := x.Build
		if b.Provider != s.Provider || b.Project != s.Project || b.Workflow != s.Workflow || strconv.FormatInt(b.Run, 10) != s.Run || b.SHA != s.SHA || b.Digest != s.Digest ||
			x.Scope.Project != s.Project || x.Scope.SHA != s.SHA || x.Scope.Digest != s.Digest || x.CI.Provider != s.Provider || x.CI.Project != s.Project || x.CI.Workflow != s.Workflow {
			return result("scope_mismatch")
		}
		// A valid build signature cannot attest to a failed or incomplete
		// export. Preserve the one-use marker until the evidence is complete.
		checks, err := ReviewRelease(release)
		if err != nil || len(checks) == 0 {
			return result("invalid_response")
		}
		for _, c := range checks {
			if c.State != "ok" {
				return result("release_unverified")
			}
		}
		if s.Provider == "gitflic" && !x.explicitPipelineProject() {
			return result("project_unverified")
		}
	}
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return result("invalid_store")
	}
	identity, _ := json.Marshal([]string{s.Provider, s.Project, s.Workflow, s.Run})
	id := sha256.Sum256(identity)
	path := filepath.Join(dir, hex.EncodeToString(id[:])+".used")
	if accept != nil {
		fp := sha256.Sum256(key)
		if !accept(CheckedBuild{s.buildTarget, s.Issued, hex.EncodeToString(fp[:])}) {
			return result("source_changed")
		}
	}
	if !consume {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			return result("ok")
		}
		return result("replay")
	}
	marker, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(e, os.ErrExist) {
		return result("replay")
	}
	if e != nil {
		return result("invalid_store")
	}
	if marker.Close() != nil {
		return result("invalid_store")
	}
	return result("ok")
}
