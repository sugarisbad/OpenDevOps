"""CI native standalone binary swap only. Never open the operator's data."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

assert os.environ["RUNNER_ENVIRONMENT"] == "github-hosted"
old = "864def54dcf6114ac11a48a0b0b8144c72ed22d0"
with tempfile.TemporaryDirectory() as work:
    root = Path(work)
    cli = root/("opendevops.exe" if os.name=="nt" else "opendevops")
    source = root/"old"
    source.mkdir()
    subprocess.run(["git","archive","--format=zip","-o",str(root/"old.zip"),old],check=True)
    shutil.unpack_archive(root/"old.zip",source)
    for folder in (source,Path.cwd()):
        subprocess.run(["go","build","-mod=readonly","-trimpath","-o",str(cli), "./cmd/opendevops"],cwd=folder,check=True)
        assert subprocess.check_output([cli,"version"],cwd=root).strip()==(b"opendevops 3.0.0" if folder==source else b"opendevops 3.1.0")
        if folder==source:
            shutil.copy2(cli,root/"previous")
        else:
            assert cli.read_bytes()!=(root/"previous").read_bytes()
    os.replace(root/"previous",cli)
    assert subprocess.check_output([cli,"version"],cwd=root).strip()==b"opendevops 3.0.0"
    print("PASS native clean install, candidate swap and v3.0.0 binary rollback")
