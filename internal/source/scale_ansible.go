package source

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"regexp"
)

//go:embed scale-playbook.yml
var ansibleTemplate string

const ansibleConfig = `[defaults]
stdout_callback = default
callback_result_format = json
callback_format_pretty = false

[inventory]
enable_plugins = host_list
`

// Extra vars are data, never Jinja expressions, even on cores that trust them.
var ansibleScaleID = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,256}$`)

func ansiblePrepare(ctx context.Context, w *scaleWorkspace, before ScaleState, to int) ([]byte, error) {
	if !ansibleScaleID.MatchString(before.UID) || !ansibleScaleID.MatchString(before.ResourceVersion) {
		return nil, errEngine
	}
	vars, err := json.Marshal(struct {
		Before ScaleState `json:"scale_before"`
		To     int        `json:"scale_to"`
	}{before, to})
	if err != nil {
		return nil, errEngine
	}
	if err := w.write("scale-playbook.yml", []byte(ansibleTemplate)); err != nil {
		return nil, err
	}
	if err := w.write("scale-vars.json", vars); err != nil {
		return nil, err
	}
	return runAnsibleScale(ctx, w, true)
}

func ansibleExecute(ctx context.Context, w *scaleWorkspace) ([]byte, error) {
	return runAnsibleScale(ctx, w, false)
}

func runAnsibleScale(ctx context.Context, w *scaleWorkspace, check bool) ([]byte, error) {
	args := []string{"--inventory", "localhost,", "--connection", "local", "--extra-vars", "@scale-vars.json"}
	if check {
		args = append(args, "--check")
	}
	raw, err := w.run(ctx, append(args, "scale-playbook.yml")...)
	if err != nil {
		return nil, err
	}
	return ansiblePatch(raw, check)
}

// The default callback wraps debug's JSON in human-readable task output.
// Require one successful localhost result tagged with the actual run mode.
var ansibleResult = regexp.MustCompile(`(?m)^ok: \[localhost\] => \{\s*"msg":\s*"OPENDEVOPS_SCALE_PATCH:(check|execute):([A-Za-z0-9+/=]+)"\s*\}\r?$`)

func ansiblePatch(raw []byte, check bool) ([]byte, error) {
	if bytes.Count(raw, []byte("OPENDEVOPS_SCALE_PATCH:")) != 1 {
		return nil, errEngine
	}
	m := ansibleResult.FindSubmatch(raw)
	if m == nil || (string(m[1]) == "check") != check {
		return nil, errEngine
	}
	patch, err := base64.StdEncoding.Strict().DecodeString(string(m[2]))
	if err != nil || len(patch) == 0 || patch[0] != '[' || !json.Valid(patch) {
		return nil, errEngine
	}
	return patch, nil
}
