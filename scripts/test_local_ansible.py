"""Synthetic localhost only. No user playbook, hosts, credentials or flags."""
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import uuid
from approved_local import approved_cycle, reject, require, sha

PLAY = b"""---
- name: Repair disposable probe
  hosts: localhost
  gather_facts: false
  become: false
  tasks:
    - name: Set disposable port
      ansible.builtin.copy:
        content: "PORT\\n"
        dest: "{{ playbook_dir }}/probe.port"
        mode: "0600"
"""


def exercise(work, binary):
    inventory, config, play, plan, target = (work / n for n in (
        "inventory.ini", "ansible.cfg", "review.yml", "review.json", "probe.port"))
    fixed = {inventory: b"localhost ansible_connection=local\n", config: b"[defaults]\n"}
    for p, data in fixed.items():
        p.write_bytes(data)
    target.write_bytes(b"8081\n")
    target.chmod(0o600)
    revision = 1
    tools = Path(sys.executable).parent
    env = dict(PATH=f"{tools}:/usr/bin:/bin", HOME=str(work), ANSIBLE_CONFIG=str(config))

    def run(name, *args, callback=False):
        return subprocess.run([tools / name, *args], cwd=work, env=env | (
            {"ANSIBLE_STDOUT_CALLBACK": "ansible.posix.json"} if callback else {}),
            capture_output=True, check=True, timeout=20).stdout

    def read(port):
        s = target.lstat()
        require(stat.S_ISREG(s.st_mode) and stat.S_IMODE(s.st_mode) == 0o600
                and s.st_nlink == 1 and s.st_uid == os.getuid())
        raw = target.read_bytes()
        require(raw == f"{port}\n".encode())
        return str(revision), sha(f"{s.st_dev}:{s.st_ino}:{s.st_ctime_ns}:".encode() + raw)

    def source(port):
        require(port in (8080, 8081))
        files = fixed | {play: PLAY.replace(b"PORT", str(port).encode())}
        require(all(not p.is_symlink() and p.read_bytes() == data for p, data in files.items()))
        require(all(p in [*files, target, plan] or p.name in (".ansible", ".cache", ".ansible-lint")
                    for p in work.iterdir()))
        return sha(b"\0".join(files.values()))

    def check(port, src, digest):
        require(source(port) == src and not plan.is_symlink() and sha(plan.read_bytes()) == digest)

    def execute(changes, *args):
        raw = run("ansible-playbook", "-i", "inventory.ini", "review.yml", *args, callback=True)
        report = json.loads(raw)
        require(list(report["stats"]) == ["localhost"])
        stats = report["stats"]["localhost"]
        require(stats["changed"] == changes and stats["ok"] == 1 and not stats["failures"] and not stats["unreachable"])
        return raw

    def prepare(port):
        play.write_bytes(PLAY.replace(b"PORT", str(port).encode()))
        src = source(port)
        run("ansible-lint", "--offline", "review.yml")
        hosts = json.loads(run("ansible-inventory", "-i", "inventory.ini", "--list"))
        require(hosts["_meta"]["hostvars"] == {"localhost": {"ansible_connection": "local"}})
        require(source(port) == src)
        raw = execute(1, "--check", "--diff")
        task, = json.loads(raw)["plays"][0]["tasks"]
        diff, = task["hosts"]["localhost"]["diff"]
        require(diff["before"] == f"{16161-port}\n" and diff["after"] == f"{port}\n")
        plan.write_bytes(raw)
        digest = sha(raw)
        for path, unsafe in ((inventory, b"remote"), (play, b"become: true"),
                             (play, b"shell: denied"), (config, b"plugins"), (plan, b"changed")):
            saved = path.read_bytes()
            path.write_bytes(saved + unsafe)
            reject(lambda: check(port, src, digest))
            path.write_bytes(saved)
        return src, digest

    def apply(port):
        nonlocal revision
        execute(1)
        revision += 1
        result = read(port)
        source(port)
        execute(0)
        require(read(port) == result)

    target.write_bytes(b"9000\n")
    reject(lambda: read(8081))
    target.write_bytes(b"8081\n")
    approved_cycle(binary, work.parent, "ansible", str(uuid.uuid4()), str(uuid.uuid4()), read, prepare, check, apply)


if __name__ == "__main__":
    require(os.getenv("RUNNER_ENVIRONMENT") == "github-hosted" and os.getenv("OD_LOCAL_LAB") == "disposable-only")
    require(os.getuid() != 0 and sys.argv[1:] == [str(Path(os.environ["GITHUB_WORKSPACE"]) / "opendevops")])
    with tempfile.TemporaryDirectory() as folder:
        work = Path(folder) / "fixture"
        work.mkdir(mode=0o700)
        exercise(work, Path(sys.argv[1]))
