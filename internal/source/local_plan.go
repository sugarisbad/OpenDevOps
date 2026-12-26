package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/analysis"
)

var localPlanError = errors.New("isolated plan failed; verify tool path, trusted SHA-256 and supported CLI version")

// LocalPlan executes only a reviewed built-in terraform_data template. No
// arbitrary project, backend, provider plugin or caller-supplied CLI arguments.
func LocalPlan(ctx context.Context, tool, pin string, replicas int) (result analysis.PlanRisk, err error) {
	if replicas < 1 || replicas > 100 || !filepath.IsAbs(tool) || len(pin) != 64 {
		return result, localPlanError
	}
	name := filepath.Base(tool)
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	if name != "terraform"+suffix && name != "tofu"+suffix {
		return result, localPlanError
	}
	dir, e := os.MkdirTemp("", "opendevops-local-plan-")
	if e != nil {
		return result, localPlanError
	}
	defer func() {
		// Windows may briefly retain a handle on the just-exited executable.
		for i := 0; i < 6; i++ {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep((1 << i) * 25 * time.Millisecond)
		}
		err = errors.Join(err, errors.New("private plan directory cleanup failed"))
	}()
	st, e := os.Lstat(tool)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 256<<20 {
		return result, localPlanError
	}
	src, e := os.Open(tool)
	if e != nil {
		return result, localPlanError
	}
	defer src.Close()
	path := filepath.Join(dir, name)
	dst, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if e != nil {
		return result, localPlanError
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(dst, h), io.LimitReader(src, 256<<20))
	if dst.Close() != nil || e != nil || n != st.Size() || hex.EncodeToString(h.Sum(nil)) != pin {
		return result, localPlanError
	}
	text := fmt.Sprintf("resource \"terraform_data\" \"preview\" {\n  input = %d\n}\n", replicas)
	if os.WriteFile(filepath.Join(dir, "main.tf"), []byte(text), 0600) != nil || os.WriteFile(filepath.Join(dir, "cli.tfrc"), nil, 0600) != nil {
		return result, localPlanError
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for _, args := range [][]string{{"fmt", "-check"}, {"validate", "-json"}, {"plan", "-refresh=false", "-input=false", "-out=preview.plan"}, {"show", "-json", "preview.plan"}} {
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir = dir
		cmd.WaitDelay = 2 * time.Second
		cmd.Env = []string{"HOME=" + dir, "USERPROFILE=" + dir, "TMP=" + dir, "TEMP=" + dir, "TMPDIR=" + dir, "TF_CLI_CONFIG_FILE=" + filepath.Join(dir, "cli.tfrc"), "TF_IN_AUTOMATION=1", "CHECKPOINT_DISABLE=1"}
		var b buffer
		cmd.Stdout = &b
		if cmd.Run() != nil || b.overflow {
			return result, fmt.Errorf("isolated %s command failed or exceeded limits", args[0])
		}
		if args[0] == "show" {
			r, e := analysis.ReviewSavedPlan(b.data.Bytes())
			if e != nil || r.Summary.Create != 1 || r.Blocked || len(r.Modules) != 1 || r.Modules[0].Resources != 1 {
				return result, errors.New("unexpected local plan contents")
			}
			return r, nil
		}
	}
	return result, localPlanError
}
