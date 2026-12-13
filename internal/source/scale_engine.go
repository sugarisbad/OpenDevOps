package source

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	ErrScaleDrift    = errors.New("reviewed inputs or tools changed")
	errEngine        = errors.New("cannot produce the exact conditional scale patch")
	terraformVersion = regexp.MustCompile(`^1\.[0-9]+\.[0-9]+$`)
	ansibleVersion   = regexp.MustCompile(`^ansible-playbook \[core (2\.[0-9]+\.[0-9]+)\]$`)
	clientVersion    = regexp.MustCompile(`^v1\.[0-9]+\.[0-9]+([-+][A-Za-z0-9.-]+)?$`)
)

// ScaleEvidence is the reproducible part of a live review. The workspace
// digest is separate because a saved plan can include timestamps.
type ScaleEvidence struct {
	ToolVersion     string `json:"tool_version,omitempty"`
	KubectlVersion  string `json:"kubectl_version,omitempty"`
	InputSHA256     string `json:"input_sha256,omitempty"`
	WorkspaceSHA256 string `json:"workspace_sha256,omitempty"`
}

type scaleTool struct {
	Path   string
	SHA256 string
}

func identifyTool(name string) (scaleTool, error) {
	path, err := exec.LookPath(name)
	if err != nil || !filepath.IsAbs(path) {
		return scaleTool{}, errEngine
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 512<<20 {
		return scaleTool{}, errEngine
	}
	f, err := os.Open(path)
	if err != nil {
		return scaleTool{}, errEngine
	}
	defer f.Close()
	hash := sha256.New()
	if n, err := io.Copy(hash, io.LimitReader(f, info.Size()+1)); err != nil || n != info.Size() {
		return scaleTool{}, errEngine
	}
	return scaleTool{path, hex.EncodeToString(hash.Sum(nil))}, nil
}

func (t scaleTool) matches(name string) bool {
	current, err := identifyTool(name)
	return err == nil && current == t
}

type scaleWorkspace struct {
	dir, exe, engine string
}

func (w *scaleWorkspace) write(name string, data []byte) error {
	f, err := os.OpenFile(filepath.Join(w.dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errEngine
	}
	_, err = f.Write(data)
	if f.Close() != nil || err != nil {
		return errEngine
	}
	return nil
}

// No inherited provider credentials, user config, CLI overrides or callbacks.
func (w *scaleWorkspace) env() []string {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + w.dir, "USERPROFILE=" + w.dir,
		"APPDATA=" + w.dir, "LOCALAPPDATA=" + w.dir, "TMPDIR=" + w.dir, "TEMP=" + w.dir, "TMP=" + w.dir,
		"LANG=C.UTF-8", "CHECKPOINT_DISABLE=1", "TF_IN_AUTOMATION=1", "TF_INPUT=0",
		"ANSIBLE_CONFIG=" + filepath.Join(w.dir, "ansible.cfg"), "ANSIBLE_NOCOLOR=1", "PYTHONNOUSERSITE=1"}
	for _, k := range []string{"SystemRoot", "WINDIR", "ProgramData"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func (w *scaleWorkspace) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, w.exe, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = w.dir, w.env(), 2*time.Second
	var stdout, stderr buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || stdout.overflow || stderr.overflow {
		return nil, errEngine
	}
	return stdout.data.Bytes(), nil
}

func (w *scaleWorkspace) digest() (string, error) {
	hash := sha256.New()
	left, entries := 8<<20, 128
	err := filepath.WalkDir(w.dir, func(path string, d fs.DirEntry, err error) error {
		entries--
		if err != nil || entries < 0 {
			return errEngine
		}
		name, err := filepath.Rel(w.dir, path)
		if err != nil {
			return errEngine
		}
		fmt.Fprintf(hash, "%q\n", filepath.ToSlash(name))
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > int64(left) {
			return errEngine
		}
		f, err := os.Open(path)
		if err != nil {
			return errEngine
		}
		defer f.Close()
		fmt.Fprintf(hash, "%d:", info.Size())
		n, err := io.Copy(hash, io.LimitReader(f, info.Size()+1))
		if err != nil || n != info.Size() {
			return errEngine
		}
		left -= int(n)
		return nil
	})
	return hex.EncodeToString(hash.Sum(nil)), err
}

func (w *scaleWorkspace) versions(ctx context.Context) (ScaleEvidence, error) {
	var e ScaleEvidence
	if w.engine == "terraform" {
		raw, err := w.run(ctx, "version", "-json")
		var v struct {
			Version string `json:"terraform_version"`
		}
		if err != nil || json.Unmarshal(raw, &v) != nil || !terraformVersion.MatchString(v.Version) {
			return e, errEngine
		}
		e.ToolVersion = v.Version
	} else {
		raw, err := w.run(ctx, "--version")
		line, _, _ := strings.Cut(string(raw), "\n")
		m := ansibleVersion.FindStringSubmatch(strings.TrimSpace(line))
		if err != nil || m == nil {
			return e, errEngine
		}
		e.ToolVersion = m[1]
	}
	raw, err := run(ctx, "kubectl", "version", "--client", "-o", "json")
	var v struct{ ClientVersion struct{ GitVersion string } }
	if err != nil || json.Unmarshal([]byte(raw), &v) != nil || !clientVersion.MatchString(v.ClientVersion.GitVersion) {
		return e, errEngine
	}
	e.KubectlVersion = v.ClientVersion.GitVersion
	return e, nil
}

// ScalePlan owns a private, single-use workspace. Only a validated and
// canonicalized patch can reach kubectl. Neither engine owns cluster access.
type ScalePlan struct {
	w               scaleWorkspace
	tool, client    scaleTool
	toolName        string
	target          ScaleTarget
	before, applied ScaleState
	to              int
	patch           []byte
	evidence        ScaleEvidence
	executed        bool
}

func (p *ScalePlan) Evidence() ScaleEvidence { return p.evidence }
func (p *ScalePlan) Scaler() Scaler          { return Scaler{plan: p} }

func (p *ScalePlan) Close() error {
	if os.RemoveAll(p.w.dir) != nil {
		return errors.New("cannot remove private scale workspace")
	}
	return nil
}

func checkedPatch(raw, expected []byte) ([]byte, error) {
	// Normalize key order and whitespace. Keep JSON numbers distinct from
	// strings and require exactly the four operations, in order, with no extras.
	var ops []map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&ops) != nil || d.Decode(new(any)) != io.EOF {
		return nil, errEngine
	}
	canonical, err := json.Marshal(ops)
	if err != nil || !bytes.Equal(canonical, expected) {
		return nil, errEngine
	}
	return canonical, nil
}

func PrepareScale(ctx context.Context, engine string, t ScaleTarget, before ScaleState, to int) (*ScalePlan, error) {
	toolName, template := "terraform", terraformTemplate
	switch engine {
	case "terraform":
	case "ansible":
		toolName, template = "ansible-playbook", ansibleConfig+ansibleTemplate
	default:
		return nil, errEngine
	}
	expected, err := scalePatch(before, to)
	if err != nil || ValidateScaleTarget(t) != nil {
		return nil, errEngine
	}
	tool, err := identifyTool(toolName)
	if err != nil {
		return nil, err
	}
	client, err := identifyTool("kubectl")
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "opendevops-scale-")
	if err != nil {
		return nil, errEngine
	}
	p := &ScalePlan{w: scaleWorkspace{dir, tool.Path, engine}, tool: tool, client: client, toolName: toolName, target: t, before: before, to: to}
	ok := false
	defer func() {
		if !ok {
			p.Close()
		}
	}()
	if engine == "ansible" && p.w.write("ansible.cfg", []byte(ansibleConfig)) != nil {
		return nil, errEngine
	}
	e, err := p.w.versions(ctx)
	if err != nil {
		return nil, err
	}
	prepare := terraformPrepare
	if engine == "ansible" {
		prepare = ansiblePrepare
	}
	raw, err := prepare(ctx, &p.w, before, to)
	if err != nil {
		return nil, errEngine
	}
	p.patch, err = checkedPatch(raw, expected)
	if err != nil {
		return nil, err
	}
	inputs, err := json.Marshal([]any{"scale-deployment:v1", engine, template, t, before, to, e, tool.SHA256, client.SHA256})
	if err != nil {
		return nil, errEngine
	}
	e.InputSHA256 = fmt.Sprintf("%x", sha256.Sum256(inputs))
	e.WorkspaceSHA256, err = p.w.digest()
	if err != nil {
		return nil, errEngine
	}
	p.evidence = e
	ok = true
	return p, nil
}

// Execute revalidates the saved plan/play and toolchain after approval.
// The caller must still check live scale and expiry before sending the patch.
func (p *ScalePlan) Execute(ctx context.Context) error {
	if p.executed || !p.tool.matches(p.toolName) || !p.client.matches("kubectl") {
		return ErrScaleDrift
	}
	if hash, err := p.w.digest(); err != nil || hash != p.evidence.WorkspaceSHA256 {
		return ErrScaleDrift
	}
	v, err := p.w.versions(ctx)
	if err != nil || v.ToolVersion != p.evidence.ToolVersion || v.KubectlVersion != p.evidence.KubectlVersion {
		return ErrScaleDrift
	}
	if hash, err := p.w.digest(); err != nil || hash != p.evidence.WorkspaceSHA256 {
		return ErrScaleDrift
	}
	execute := terraformExecute
	if p.w.engine == "ansible" {
		execute = ansibleExecute
	}
	raw, err := execute(ctx, &p.w)
	if err != nil {
		return errEngine
	}
	patch, err := checkedPatch(raw, p.patch)
	if err != nil {
		return err
	}
	if !p.tool.matches(p.toolName) || !p.client.matches("kubectl") {
		return ErrScaleDrift
	}
	p.patch, p.executed = patch, true
	return nil
}
