#!/usr/bin/env python3
"""Exercise the real CLI and OpenSSH on a disposable Ubuntu runner."""

import json
import os
from pathlib import Path
import pwd
import shlex
import socket
import subprocess
import sys
import tempfile
import time


HOST = "127.0.0.1"
UNIT = "systemd-journald.service"
REQUEST = "Check Linux service, disk and pressure"
COMMANDS = {
    "service": ["/usr/bin/systemctl", "show", "--no-pager", "--property=LoadState,ActiveState", "--", UNIT],
    "disk": ["/usr/bin/df", "-Pk", "/"],
    "pressure": ["/usr/bin/grep", "-H", "^some ", "/proc/pressure/cpu", "/proc/pressure/memory", "/proc/pressure/io"],
}


def remote(root):
    """sshd ForceCommand: record every attempt, execute only fixed argv."""
    original = os.environ.get("SSH_ORIGINAL_COMMAND")
    kind = next((k for k, args in COMMANDS.items() if original == "LC_ALL=C " + shlex.join(args)), None)
    with (root / "commands").open("a") as trace:
        print(kind or "unexpected", file=trace)
    if not kind:
        sys.exit("Unexpected SSH command")
    output = subprocess.check_output(COMMANDS[kind], env={"LC_ALL": "C"}, timeout=10)
    (root / kind).write_bytes(output)
    sys.stdout.buffer.write(output)


def verify_linux(rows, root):
    # Compare with the exact samples returned over SSH; PSI can change between reads.
    service, disk, pressure = rows
    if service != {"kind": "service", "load_state": "loaded", "active_state": "active"}:
        raise AssertionError(f"Expected {UNIT} to be loaded and active")
    used = (root / "disk").read_text().splitlines()[1].split()[-2]
    if disk != {"kind": "disk", "used_percent": int(used.removesuffix("%"))}:
        raise AssertionError("Wrong root filesystem summary")
    expected = {"kind": "pressure"}
    for line in (root / "pressure").read_text().splitlines():
        resource = Path(line.split(":")[0]).name
        expected[resource + "_avg60"] = float(line.split("avg60=")[1].split()[0])
    if pressure != expected or len(expected) != 4:
        raise AssertionError("Wrong CPU, memory or I/O pressure summary")


def exercise(root, user, port, log):
    cli = Path("./opendevops").resolve(strict=True)
    identity = root / "client"
    known = root / "known hosts"
    trace = root / "commands"
    trace.touch()
    env = {"PATH": "/usr/bin:/bin", "HOME": str(root), "XDG_CONFIG_HOME": str(root / "config")}
    address = f"[{HOST}]:{port}"
    trusted = f"{address} {(root / 'host.pub').read_text()}"
    mismatch = f"{address} {(root / 'client.pub').read_text()}"

    def plan(label, code, trust=trusted, *, account=user, answer="yes\n", request=REQUEST, preview=False):
        known.write_text(trust)
        args = [cli, "plan", "--ssh-host", HOST, "--ssh-user", account, "--ssh-port", str(port),
                "--known-hosts", known, "--identity", identity]
        if request == REQUEST:
            args.extend(["--service", UNIT])
        if not preview:
            args.append("--run")
        offset = log.stat().st_size
        result = subprocess.run(
            [*args, "--json", request], input=answer, text=True, capture_output=True,
            cwd=root, env=env, timeout=55,
        )
        events = log.read_bytes()[offset:]
        connections = events.count(b"Connection from 127.0.0.1 ")
        accepted = events.count(b"Accepted publickey")
        commands = trace.read_text().splitlines()
        kinds = list(COMMANDS) if request == REQUEST else ["disk"]
        if known.read_bytes() != trust.encode():
            raise AssertionError(f"{label}: SSH trust file was modified")
        if result.returncode != code:
            raise AssertionError(
                f"{label}: expected exit {code}, got {result.returncode}; "
                f"{connections} connections, {accepted} authenticated, commands: {commands}"
            )
        output = result.stdout + result.stderr
        if any(value in output for value in (
            str(identity), "PRIVATE KEY", "ssh-ed25519", "SHA256:", "REMOTE HOST IDENTIFICATION",
            "Host key verification failed", "LC_ALL=C", "LoadState=", "1024-blocks", "avg10=",
        )):
            raise AssertionError(f"{label}: exposed SSH details or raw command output")
        collect = not preview and answer == "yes\n" and account == user
        if collect:
            if "read-only plan" not in result.stderr or "Type yes" not in result.stderr:
                raise AssertionError(f"{label}: expected a read-only confirmation prompt")
            if connections != len(kinds):
                raise AssertionError(f"{label}: expected one connection per check, got {connections}")
        elif connections:
            raise AssertionError(f"{label}: connected without approval or a valid user")
        if collect and code == 0:
            if commands != kinds:
                raise AssertionError("Expected exactly the three fixed commands in plan order")
        elif commands or accepted:
            raise AssertionError(f"{label}: unexpected authentication or remote command")

        if code == 2 and not collect:
            reason = "non-root" if account == "root" else "cancelled before collection"
            if result.stdout or reason not in result.stderr:
                raise AssertionError(f"{label}: expected {reason}")
        else:
            report = json.loads(result.stdout)
            status = "planned" if preview else "failed" if code else "ok"
            steps = [(s["kind"], s["status"]) for s in report["steps"]]
            if report["command"] != "plan" or steps != [(k, status) for k in kinds]:
                raise AssertionError(f"{label}: wrong plan steps or status")
            if status == "ok":
                verify_linux(report["linux"], root)
            elif report.get("linux") or (code and "incomplete" not in result.stderr):
                raise AssertionError(f"{label}: unexpected results or missing incomplete report error")
        print(f"{label} (exit {code})")

    plan("preview", 0, preview=True)
    plan("refused", 2, answer="no\n")
    plan("EOF", 2, answer="")
    plan("root rejected", 2, account="root")
    for label, trust in [("unknown host", ""), ("mismatched host key", mismatch)]:
        plan(label, 2, trust)
        plan(label + " (disk alone)", 2, trust, request="Check disk")
    import hashlib
    import uuid
    import platform_pipe
    digest = lambda data: hashlib.sha256(data).hexdigest()
    pin = digest(trusted.encode())
    platform_pipe.gate(["inspect", str(uuid.uuid4()), str(uuid.uuid4()), "1", pin, uuid.uuid4().hex,
                        "ssh", "1", digest(REQUEST.encode()), digest(json.dumps(COMMANDS, sort_keys=True).encode())])
    if digest(f"{address} {(root / 'host.pub').read_text()}".encode()) != pin:
        raise AssertionError("host changed")
    plan("trusted service, disk and pressure", 0)
    platform_pipe.report(digest(b"".join((root / k).read_bytes() for k in COMMANDS)))


def main():
    if os.geteuid() == 0:
        sys.exit("Run the SSH integration as the non-root runner")
    account = pwd.getpwuid(os.geteuid())
    # Keep authorized_keys below the runner's home for sshd StrictModes.
    with tempfile.TemporaryDirectory(prefix="opendevops-ssh.", dir=account.pw_dir) as directory:
        root = Path(directory)
        for name in ("host", "client"):
            subprocess.run(
                ["/usr/bin/ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", root / name],
                check=True, timeout=10,
            )
        authorized = root / "authorized_keys"
        authorized.write_text("restrict " + (root / "client.pub").read_text())
        authorized.chmod(0o600)
        with socket.socket() as sock:
            sock.bind((HOST, 0))
            port = sock.getsockname()[1]
        forced = shlex.join(["/usr/bin/python3", "-I", str(Path(__file__).resolve()), "--remote", directory])
        config = root / "sshd_config"
        config.write_text(f"""\
ListenAddress {HOST}:{port}
HostKey {root}/host
PidFile {root}/sshd.pid
AuthorizedKeysFile {root}/authorized_keys
AllowUsers {account.pw_name}
PermitRootLogin no
AuthenticationMethods publickey
PasswordAuthentication no
KbdInteractiveAuthentication no
UsePAM no
DisableForwarding yes
PermitTTY no
PermitUserRC no
ForceCommand {forced}
LogLevel VERBOSE
""")
        log = root / "sshd.log"
        log.touch()
        server = subprocess.Popen(
            ["/usr/sbin/sshd", "-D", "-E", log, "-f", config],
            env={"PATH": "/usr/bin:/bin"}, stdin=subprocess.DEVNULL,
        )
        try:
            deadline = time.monotonic() + 10
            while f"Server listening on {HOST} port {port}." not in log.read_text():
                if server.poll() is not None or time.monotonic() >= deadline:
                    raise RuntimeError(f"sshd did not start: {log.read_text()}")
                time.sleep(0.05)
            exercise(root, account.pw_name, port, log)
        finally:
            server.terminate()
            try:
                server.wait(timeout=5)
            except subprocess.TimeoutExpired:
                server.kill()
                server.wait(timeout=5)


if __name__ == "__main__":
    if sys.argv[1:2] == ["--remote"]:
        remote(Path(sys.argv[2]))
    else:
        main()
