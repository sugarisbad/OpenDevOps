"""Build the standalone browser bundle into dist/web with the installed Go SDK."""

import gzip
import os
from pathlib import Path
import shutil
import subprocess
import sys

root = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(root / "scripts"))
from web_pages import render_pages
go = os.environ.get("GO", "go")
sdk = Path(subprocess.check_output([go, "env", "GOROOT"], text=True).strip())
out = root / "dist" / "web"
out.mkdir(parents=True, exist_ok=True)
cli = root / "dist" / ("web-preview.exe" if os.name == "nt" else "web-preview")
subprocess.run([go, "build", "-trimpath", "-o", str(cli), "./cmd/opendevops"], cwd=root, check=True)
examples = subprocess.check_output([sys.executable, str(root / "scripts/web_examples.py"), str(cli)])
(out / "examples.json").write_bytes(examples)
wasm = out / "engine.wasm"
subprocess.run(
    [go, "build", "-trimpath", "-ldflags=-s -w", "-o", str(wasm), "./cmd/opendevops-wasm"],
    cwd=root, env={**os.environ, "GOOS": "js", "GOARCH": "wasm"}, check=True,
)
shutil.copyfile(sdk / "lib/wasm/wasm_exec.js", out / "wasm_exec.js")
shutil.copyfile(sdk / "LICENSE", out / "go-license.txt")
shutil.copyfile(root / "LICENSE", out / "license.txt")
shutil.copytree(root / "web/fonts", out / "fonts", dirs_exist_ok=True)
shutil.copytree(root / "web/icons", out / "icons", dirs_exist_ok=True)
shutil.copytree(root / "web/brand", out / "brand", dirs_exist_ok=True)
render_pages(root / "web", out)
for name in ("app.css", "app.js", "console.js", "console.css", "worker.js", "mark.svg", "cli.js", "cli.css"):
    shutil.copyfile(root / "web" / name, out / name)
# Only the presentation helper is shared. No broker code in the static bundle.
console = out / "console.js"
console.write_bytes((root / "internal/taskapi/workspace.js").read_bytes() + b"\n;" + console.read_bytes())
wasm.with_suffix(".wasm.gz").write_bytes(gzip.compress(wasm.read_bytes(), compresslevel=7, mtime=0))
