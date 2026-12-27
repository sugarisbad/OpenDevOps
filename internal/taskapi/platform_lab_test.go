package taskapi

import (
	"bufio"
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Disposable CI only. No play, path, host or command is supplied by the UI.
func disposableRunner(t *testing.T, s *Server, cert *x509.Certificate, secret string) func(string) string {
	d := os.Getenv("OD_TEST_LAB")
	if os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" || !filepath.IsAbs(d) || os.Getenv("GOOS") == "windows" {
		t.Fatal("CI only")
	}
	work := t.TempDir()
	write := func(name, value string) {
		if os.WriteFile(filepath.Join(work, name), []byte(value), 0600) != nil {
			t.Fatal("fixture")
		}
	}
	write("cert", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})))
	write("pin", s.host+" "+filepath.Join(work, "cert"))
	write("probe.port", "8081\n")
	vault := func(op, key string) *exec.Cmd {
		role := "uri"
		if op == "lease" || op == "dispatch" {
			role = "worker"
		}
		cmd := exec.CommandContext(t.Context(), filepath.Join(d, "vault"), op, "local", "demo", "test", "lab-runner", filepath.Join(d, role), filepath.Join(d, key))
		cmd.Env = []string{"PGSSLROOTCERT=" + filepath.Join(d, "crt"), "OD_LOCAL_LAB=disposable-only", "OD_LAB_PIN=" + filepath.Join(work, "pin")}
		return cmd
	}
	put := vault("put", "old")
	put.Stdin = strings.NewReader(secret)
	if put.Run() != nil {
		t.Fatal("seal")
	}
	read := func(name string) string {
		path := filepath.Join(work, name)
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 {
			t.Fatal("fixture drift")
		}
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal("read")
		}
		return string(b)
	}
	execute := func(check bool) string {
		ctx, stop := context.WithTimeout(t.Context(), 7*time.Second)
		defer stop()
		args := []string{"--as=805306368", "--cpu=6", "--fsize=8388608", "--", filepath.Join(d, "env/bin/ansible-playbook"), "-i", "localhost,", "-c", "local", "play.yml"}
		if check {
			args = append(args, "--check", "--diff")
		}
		cmd := exec.CommandContext(ctx, "/usr/bin/prlimit", args...)
		cmd.Dir = work
		cmd.Env = []string{"HOME=" + work, "PATH=" + filepath.Join(d, "env/bin") + ":/usr/bin:/bin", "LANG=C.UTF-8", "ANSIBLE_NOCOLOR=1"}
		out, e := cmd.Output()
		if e != nil || !bytes.Contains(out, []byte("failed=0")) {
			t.Fatal("Ansible lab failed")
		}
		return string(out)
	}
	var args []string
	var before, after, source, plan string
	var serial int
	scope, uid := "b973c738-d120-4382-a4a0-73da2b612913", "a96e333d-2045-4904-ba00-d9719e62b67d"
	incident := randomID()
	bridge := platformAdapters(t)
	var external bool
	return func(step string) string {
		if step == "next" {
			if serial == 0 {
				step = "repair"
			} else if serial == 1 {
				step = "rollback"
			} else {
				external = true
				raw := bridge.next()
				if raw == "done" {
					if vault("revoke", "old").Run() != nil {
						t.Fatal("revoke")
					}
					return raw
				}
				if json.Unmarshal([]byte(raw), &args) != nil {
					t.Fatal("invalid tuple")
				}
				return raw
			}
		}
		if step == "repair" || step == "rollback" {
			serial++
			before, after = "8081\n", "8080\n"
			if step == "rollback" {
				before, after = after, before
			}
			if read("probe.port") != before {
				t.Fatal("precondition")
			}
			play := "- hosts: localhost\n  gather_facts: false\n  become: false\n  tasks:\n    - ansible.builtin.copy:\n        dest: '{{ playbook_dir }}/probe.port'\n        content: " + fmt.Sprintf("%q", after) + "\n        mode: '0600'\n"
			write("play.yml", play)
			source = digest(play)
			report := execute(true)
			if !strings.Contains(report, "changed=1") || read("probe.port") != before {
				t.Fatal("check mode")
			}
			write("plan", report)
			plan = digest(report)
			rev := fmt.Sprint(serial)
			args = []string{step, scope, uid, rev, digest(uid + rev + before), incident, "ansible", rev, source, plan}
			b, _ := json.Marshal(args)
			return string(b)
		}
		s.mu.Lock()
		tasks := s.projects["demo"].tasks
		job := tasks[len(tasks)-1]
		s.mu.Unlock()
		if job.Lab == nil || *job.Lab != *labChange(args) || job.State != "queued" {
			t.Fatal("wrong task")
		}
		lineBytes, _ := json.Marshal(args)
		line := string(lineBytes) + "\n"
		kind := job.Lab.Adapter
		if kind == "" {
			kind = "kubernetes"
		}
		reject := func(key, request string) {
			cmd := vault("dispatch", key)
			cmd.Stdin = strings.NewReader(request)
			out, e := cmd.Output()
			if e == nil || len(out) != 0 {
				t.Fatal("unexpected credential release")
			}
		}
		reject("new", line)
		reject("absent", line)
		write("pin", "127.0.0.1:1 "+filepath.Join(work, "cert"))
		reject("old", line)
		write("pin", s.host+" "+filepath.Join(work, "cert"))
		reject("old", strings.Replace(line, args[4], digest("drift"), 1))
		c := vault("dispatch", "old")
		in, _ := c.StdinPipe()
		out, _ := c.StdoutPipe()
		if c.Start() != nil {
			t.Fatal("worker")
		}
		fmt.Fprint(in, line)
		if s, e := bufio.NewReader(out).ReadString('\n'); e != nil || s != "authorized\n" {
			t.Fatal("lease")
		}
		var result string
		if external {
			result = bridge.run()
		} else {
			if read("probe.port") != before || digest(read("play.yml")) != source || digest(read("plan")) != plan {
				t.Fatal("drift")
			}
			if !strings.Contains(execute(false), "changed=1") || read("probe.port") != after {
				t.Fatal("apply")
			}
			result = digest(uid + fmt.Sprint(serial+1) + after)
		}
		fmt.Fprintln(in, result)
		in.Close()
		if c.Wait() != nil {
			t.Fatal("finish")
		}
		reject("old", line)
		if !external && !strings.Contains(execute(true), "changed=0") {
			t.Fatal("not idempotent")
		}
		if external {
			fmt.Fprintln(bridge.input, "recorded")
		}
		t.Log("PASS Chrome dispatch", kind, args[0], "verified read-back, replay, drift, wrong pin and absent key refusal")
		return "ok"
	}
}
