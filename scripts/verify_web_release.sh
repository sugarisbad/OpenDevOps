#!/bin/sh
# Run before switching Nginx to a new release. No customer data or cloud access.
set -eu
cd /opt/opsmith-app
site=${1:-site/current}
tools=${2:-tools/current}
test -s "$site/engine.wasm"
gzip -t "$site/engine.wasm.gz"
docker exec opsmith-app nginx -t
work=$(mktemp -d /opt/opsmith-preview-XXXXXXXX)
trap 'rm -rf "$work"' EXIT
install -m 755 "$tools/opendevops" "$work/opendevops"
install -m 644 "$tools/web_examples.py" "$work/web_examples.py"
chmod 755 "$work"
runuser -u nobody -- env -i PATH=/usr/bin:/bin HOME=/nonexistent \
    python3 -I "$work/web_examples.py" "$work/opendevops" > "$work/previews.json"
python3 -I - "$site/examples.json" "$work/previews.json" <<'PY'
import json, sys
with open(sys.argv[1]) as f, open(sys.argv[2]) as g:
    built, native = json.load(f), json.load(g)
if native != built or len(native) != 12:
    raise SystemExit("OpenDevOps preview mismatch")
print("OpenDevOps CLI: 12 previews match the web build")
PY
