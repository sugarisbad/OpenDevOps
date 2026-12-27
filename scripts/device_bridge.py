"""Linux host side only. Private pipes to a separately launched disposable 3.1 lab."""
from pathlib import Path
import os
import subprocess
import sys

def main():
    if os.geteuid() == 0 or len(sys.argv) != 1 or sys.stdin.isatty():
        raise SystemExit("Require unprivileged user and private broker pipes")
    runner = Path(__file__).resolve().parents[1] / "od-runner"
    if runner.is_symlink() or runner.stat().st_mode & 0o022:
        raise SystemExit("Use a trusted private od-runner binary")
    source = sys.stdin.buffer
    def receive(prefix):
        while True:
            line = source.readline(2049)
            if not line:
                return None
            if len(line) > 2048 or not line.endswith(b"\n"):
                raise SystemExit("Invalid broker framing")
            if line.startswith(prefix):
                return line
            if line.startswith(b"OD_"):
                raise SystemExit("Unexpected broker frame")
    while True:
        plan = receive(b"OD_REQUEST ")
        if plan is None:
            return
        with subprocess.Popen([runner, "bridge"], stdin=subprocess.PIPE, stdout=subprocess.PIPE) as gate:
            try:
                for line, expected in ((plan, b"authorized\n"), (None, b"recorded\n")):
                    frame = line or receive(b"OD_RESULT ")
                    if frame is None:
                        raise SystemExit("Missing read-back. Inspect broker.")
                    gate.stdin.write(frame)
                    gate.stdin.flush()
                    if gate.stdout.readline(32) != expected:
                        raise SystemExit("No receipt. Inspect local broker before retry.")
                    sys.stdout.buffer.write(expected)
                    sys.stdout.buffer.flush()
                if gate.wait(timeout=5):
                    raise SystemExit("Gate failed")
            finally:
                if gate.poll() is None:
                    gate.kill()

if __name__ == "__main__":
    main()
