package source

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestInfraK3sRender(t *testing.T) {
	s := InfraSpec{Mode: "k3s", Workers: 12, Version: "v1.34.3+k3s1", Output: "{{ untrusted }}"}
	play := infraK3s(s)
	for _, want := range []string{
		"len(nodes) != 13", "ansible.builtin.add_host:", "StrictHostKeyChecking=yes", "BatchMode=yes",
		"node_ip in ansible_facts.all_ipv4_addresses", "any_errors_fatal: true",
		"v1.34.3%2Bk3s1/sha256sum-amd64.txt", "v1.34.3%2Bk3s1/k3s", `checksum: "sha256:`,
		"--tls-san={{ ansible_host }}", "--agent-token-file=", "::node:", "ansible.builtin.systemd_service:",
		"--server=https://{{ hostvars['k3s-0'].node_ip }}:6443", "--for=condition=Ready",
	} {
		if !strings.Contains(play, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, unsafe := range []string{s.Output, "@NODES@", "@VERSION@", "@RELEASE@", "ansible.builtin.shell:",
		"curl ", "StrictHostKeyChecking=no", "/server/token", "/server/node-token", "--token="} {
		if strings.Contains(play, unsafe) {
			t.Errorf("unexpected %q", unsafe)
		}
	}
	for _, bad := range []InfraSpec{
		{Workers: 0, Version: s.Version}, {Workers: 13, Version: s.Version},
		{Workers: 1, Version: s.Version + "\n  hosts: all"}, {Workers: 1, Version: "latest"},
	} {
		if infraK3s(bad) != "" {
			t.Fatal("rendered an invalid fleet size or release")
		}
	}
}

// Parse the playbook and exercise just its two controller-side data transforms
// in an isolated directory. No Ansible, SSH, network or remote commands.
func TestInfraK3sController(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	python, err := exec.LookPath("python")
	if err != nil {
		python, err = exec.LookPath("python3")
	}
	if err != nil || exec.CommandContext(ctx, python, "-B", "-c", "import yaml").Run() != nil {
		t.Skip("offline PyYAML not installed")
	}
	cmd := exec.CommandContext(ctx, python, "-B", "-c", `
import base64, json, os, pathlib, stat, subprocess, sys, yaml
local, fleet, export = yaml.safe_load(sys.stdin)
assert local["hosts"] == export["hosts"] == "localhost"
assert fleet["become"] and fleet["any_errors_fatal"] and fleet["strategy"] == "linear"
validate, = [t for t in local["tasks"] if "ansible.builtin.command" in t]
publish, = export["tasks"]
assert publish["no_log"] and not publish["diff"]
def run(task, ok, *args, data=b""):
    script = task["ansible.builtin.command"]["argv"][3]
    if os.name == "nt" and task is validate:
        # Model only the private POSIX project metadata on Windows test hosts.
        script = "import os, types\nos.getuid = lambda: 1\nos.stat = lambda p: types.SimpleNamespace(st_uid=1, st_mode=0o700)\n" + script
    result = subprocess.run([sys.executable, "-I", "-S", "-c", script, *args], input=data, capture_output=True, timeout=5)
    if (result.returncode == 0) != ok:
        raise RuntimeError(result.stderr)
    return result.stdout

os.chmod(".", 0o700)
source = pathlib.Path("nodes.json")
nodes = '[{"public_ip":"8.8.8.8","private_ip":"10.0.0.1"},{"public_ip":"1.1.1.1","private_ip":"172.16.0.2"}]'
source.write_text(nodes)
assert json.loads(run(validate, True)) == json.loads(nodes)
for bad in [
    "[]", "{}", nodes.replace("1.1.1.1", "8.8.8.8"), nodes.replace("10.0.0.1", "172.16.0.2"),
    nodes.replace("10.0.0.1", "169.254.169.254"), nodes.replace("8.8.8.8", "127.0.0.1"),
    nodes.replace("8.8.8.8", "10.0.0.7"), nodes.replace("8.8.8.8", "224.1.1.1"),
    nodes.replace("8.8.8.8", "-oProxyCommand=x"), nodes.replace("8.8.8.8", "{{ 7 * 7 }}"),
    nodes.replace('"8.8.8.8"', "134744072"), nodes.replace('"public_ip":', '"public_ip":"8.8.4.4","public_ip":'),
    nodes.replace('"private_ip":', '"ansible_host":"elsewhere","private_ip":')
]:
    source.write_text(bad)
    run(validate, False)

raw = {"clusters":[{"cluster":{"certificate-authority-data":"Y2E=", "insecure-skip-tls-verify":True}}],
       "users":[{"user":{"client-certificate-data":"Y2VydA==", "client-key-data":"a2V5", "exec":{"command":"bad"}}}]}
data = base64.b64encode(json.dumps(raw).encode())
assert not run(publish, True, "8.8.8.8", data=data)
target = pathlib.Path("kubeconfig")
cfg = json.loads(target.read_text())
assert cfg["clusters"][0]["cluster"] == {"certificate-authority-data":"Y2E=", "server":"https://8.8.8.8:6443"}
assert "exec" not in cfg["users"][0]["user"]
if os.name == "posix":
    assert stat.S_IMODE(target.stat().st_mode) == 0o600
source.write_text(nodes)
run(validate, False)
run(publish, False, "1.1.1.1", data=data)
assert json.loads(target.read_text()) == cfg
`)
	cmd.Dir = t.TempDir()
	cmd.Stdin = strings.NewReader(infraK3s(InfraSpec{Mode: "k3s", Workers: 1, Version: "v1.34.3+k3s1"}))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bootstrap YAML/controller checks: %v\n%s", err, out)
	}
}
