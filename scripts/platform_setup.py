"""Initialize one local Linux Compose installation outside the checkout."""
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import sys
import bootstrap_platform

os.umask(0o077)
home = Path(os.environ["OD_HOME"])
email, binary = sys.argv[1:]
if not home.is_absolute() or home.is_symlink() or os.getuid() == 0 or home.resolve().is_relative_to(Path(__file__).resolve().parents[1]):
    sys.exit("Use a non-root account and an absolute private directory outside the checkout")
args = ["init","platform","local","demo","test","odapp","odkeeper","odworker",email]
sql = bootstrap_platform.script(args)
if home.exists():
    if home.stat().st_uid != os.getuid() or home.stat().st_mode & 0o077 or not (home/"complete").is_file() or (home/"complete").read_text()!=email:
        sys.exit("Incompatible or incomplete installation. Inspect it manually.")
    print("Existing installation preserved")
    sys.exit(0)
home.mkdir()
db, config, mail = [home/name for name in ("database","config","mail")]
for folder in (db,config,mail,home/"audit",home/"data",config/"reviews"/"demo"):
    folder.mkdir(parents=True)
for folder in (db,config,mail):
    subprocess.run(["openssl","req","-x509","-newkey","rsa:3072","-nodes","-days","90","-subj","/CN=localhost","-addext","subjectAltName=IP:127.0.0.1,DNS:localhost","-keyout","key","-out","crt"],cwd=folder,check=True,stderr=subprocess.DEVNULL)
pw = secrets.token_hex(32)
smtp = secrets.token_hex(32)
(db/"password").write_text(secrets.token_hex(32))
(db/"bootstrap.sql").write_text(f"""CREATE ROLE odmigrate NOLOGIN;
CREATE ROLE odapp LOGIN PASSWORD '{pw}';
CREATE ROLE odkeeper NOLOGIN;
CREATE ROLE odworker NOLOGIN;
ALTER DATABASE platform OWNER TO odmigrate;
SET ROLE odmigrate;
"""+sql+"\n")
(mail/"auth").write_text("local:"+smtp+"\n")
(config/"mail.crt").write_bytes((mail/"crt").read_bytes())
(config/"db.crt").write_bytes((db/"crt").read_bytes())
(config/"identity.json").write_text(json.dumps(dict(Tenant="local",Project="demo",Environment="test",Database=f"postgres://odapp:{pw}@127.0.0.1:55436/platform?sslmode=verify-full",SMTP="127.0.0.1:1465",From="broker@example.invalid",User="local",Password=smtp,Memory=True)))
(config/"access").write_text("demo operator "+secrets.token_hex(32)+" operator\n")
(config/"reviews/demo/target").write_text("test\n")
shutil.copyfile(binary,config/"opendevops")
(config/"opendevops").chmod(0o500)
(home/"complete").write_text(email)
