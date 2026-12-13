"""Disposable local Git fixture shared by release and JSON Schema checks."""

import os
from pathlib import Path
import shutil
import subprocess


def fix_fixture(directory):
    repo = Path(directory) / "pin sample"
    repo.mkdir()
    git_path = shutil.which("git")
    if not git_path:
        raise RuntimeError("The fix acceptance test requires Git")
    env = {
        "PATH": os.environ["PATH"], "HOME": str(repo), "USERPROFILE": str(repo),
        "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull, "GIT_TERMINAL_PROMPT": "0",
    }
    for key in ("SystemRoot", "WINDIR", "TEMP", "TMP", "ProgramData"):
        if key in os.environ:
            env[key] = os.environ[key]

    def git(*args):
        return subprocess.check_output(
            [git_path, "-c", "core.autocrlf=false", "-c", "user.name=Fixture",
             "-c", "user.email=fixture@example.invalid", *args],
            cwd=repo, env=env, timeout=15, stderr=subprocess.PIPE,
        )

    git("init", "--initial-branch=main", "--object-format=sha1")
    path = repo / "Dockerfile"
    path.write_bytes(b"# synthetic-private\nFROM alpine:latest\nRUN echo fixture\n")
    git("add", "Dockerfile")
    git("commit", "-m", "Add example")
    commit = git("rev-parse", "HEAD").decode().strip()
    path.write_bytes(b"FROM staged-private:latest\n")
    git("add", "Dockerfile")
    path.write_bytes(b"FROM unstaged-private:latest\n")
    digest = "sha256:" + "a" * 64
    args = ["fix", "--repo", str(repo), "--base", "main", "--file", "Dockerfile",
            "--line", "2", "--digest", digest]

    def verify(report):
        if (report["status"] != "tested" or report["tests"] != "passed" or report["base_sha"] != commit
                or "private" in report["diff"] or "+FROM alpine@" + digest not in report["diff"]
                or "branch" in report or "plan_id" in report):
            raise AssertionError("Wrong scope or untested Dockerfile proposal")
        if (git("show", ":Dockerfile") != b"FROM staged-private:latest\n"
                or path.read_bytes() != b"FROM unstaged-private:latest\n"
                or git("rev-parse", "HEAD").decode().strip() != commit):
            raise AssertionError("Generating a proposal modified the source checkout")

    return args, verify
