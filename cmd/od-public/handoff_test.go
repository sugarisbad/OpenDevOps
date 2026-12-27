package main

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func handoffLab(t *testing.T, db *sql.DB, c *agentwire.Client, a, b, reviewer string, post func(string, string, string, string, string, int) map[string]any) {
	if os.Getenv("OD_DEVICE_CI") != "isolated" || os.Getenv("GITHUB_ACTIONS") != "true" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "-i", "--network", "none", "--read-only", "--user", "65532:65532", "--security-opt", "no-new-privileges", "--cap-drop", "ALL", "--pids-limit", "128", "--memory", "2g", "--tmpfs", "/tmp:rw,exec,nosuid,nodev,size=900m", "-e", "OD_LOCAL_LAB=disposable-only", "-e", "OD_PANEL_REQUIRED=1", "-v", os.Getenv("OD_IAC_DIR")+":/lab:ro", "python:3.13-slim-trixie", "python", "-Bu", "/lab/check.py")
	in, _ := cmd.StdinPipe()
	defer in.Close()
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = os.Stderr
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	scanner := bufio.NewScanner(out)
	want := []string{"terraform-repair", "terraform-rollback", "tofu-repair", "tofu-rollback"}
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "OD_REQUEST ") {
			if strings.HasPrefix(line, "PASS ") || strings.HasPrefix(line, "READBACK ") || strings.HasPrefix(line, "VERSION ") {
				t.Log(line)
			}
			continue
		}
		h, err := agentwire.LocalPlan([]byte(strings.TrimPrefix(line, "OD_REQUEST ")))
		if err != nil || len(want) == 0 || h.Kind != want[0] {
			t.Fatal("unexpected target")
		}
		want = want[1:]
		if _, err = db.Exec("DELETE FROM throttle"); err != nil {
			t.Fatal(err)
		}
		post(b, "plan", h.Kind, "", h.Hash, 403)
		post(a, "plan", h.Kind, "", h.Hash, 200)
		digest := post(b, "inbox", "", "", "", 200)["requests"].([]any)[0].(map[string]any)["job"].(map[string]any)["Digest"].(string)
		post(a, "approve", "", "", digest, 403)
		post(b, "approve", "", "", strings.Repeat("0", 64), 403)
		post(b, "approve", "", "", digest, 200)
		post(b, "approve", "", "", digest, 403)
		var after string
		err = c.Gate(ctx, h, reviewer, func(context.Context) (string, error) {
			fmt.Fprintln(in, "authorized")
			for scanner.Scan() {
				s := scanner.Text()
				if strings.HasPrefix(s, "READBACK ") {
					t.Log(s)
				}
				if strings.HasPrefix(s, "OD_RESULT ") {
					after = strings.TrimPrefix(s, "OD_RESULT ")
					return after, nil
				}
			}
			return "", agentwire.ErrRefused
		})
		if err != nil {
			t.Fatal(h.Kind, err)
		}
		job := post(a, "device", "", "", "", 200)["job"].(map[string]any)
		if job["Result"] != "readback="+after || job["State"] != "reported" {
			t.Fatal("receipt mismatch")
		}
		if c.Gate(ctx, h, reviewer, func(context.Context) (string, error) { t.Fatal("replay"); return "", nil }) == nil {
			t.Fatal("duplicate claim")
		}
		fmt.Fprintln(in, "recorded")
		t.Log("verified public API handoff", h.Kind)
	}
	if e := cmd.Wait(); e != nil || len(want) != 0 {
		t.Fatal("lab incomplete", e)
	}
}
