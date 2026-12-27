#!/usr/bin/env bash
# Sourced only inside the isolated identity CI job, immediately before Chrome.
[[ "$RUNNER_ENVIRONMENT" == github-hosted && ( "$GITHUB_REF" == refs/heads/develop/platform || "$GITHUB_REF" == refs/heads/main ) ]]
(
mkdir "$RUNNER_TEMP/pilot"
cd "$RUNNER_TEMP/pilot"
curl -fsSL --proto '=https' --max-filesize 14000000 --max-time 65 -o server.zip \
  https://github.com/ggml-org/llama.cpp/releases/download/b6000/llama-b6000-bin-ubuntu-x64.zip
echo '66244356dd242ae3a2510929ec4a840db65a3f9e7ad712918dbf02a266badfa5  server.zip' | sha256sum -c -
curl -fsSL --proto '=https' --max-filesize 491400032 --max-time 180 -o model.gguf \
  'https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/9217f5db79a29953eb74d5343926648285ec7e67/qwen2.5-0.5b-instruct-q4_k_m.gguf?download=true'
echo '74a4da8c9fdbcd15bd1f6d01d621410d31c6fc00986f5eb687824e7b93d7a9db  model.gguf' | sha256sum -c -
unzip -q server.zip
)
lab="$RUNNER_TEMP/pilot"
server=$(find "$lab" -type f -name llama-server -print -quit)
test -n "$server"
chmod +x "$server"
(
  cd "$lab"
  ulimit -v 5500000
  exec env -i PATH=/usr/bin:/bin HOME="$lab" LD_LIBRARY_PATH="$(dirname "$server")" \
    timeout 360 "$server" -m model.gguf --host 127.0.0.1 --port 18089 --alias od-pilot \
    -t 2 -c 1024 -ngl 0 --seed 17 --temp 0
) > "$lab/server.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; sudo pg_dropcluster --stop "$v" odidentity' EXIT
for i in {1..45}; do
  kill -0 "$pid" || { tail -10 "$lab/server.log"; exit 1; }
  if curl --noproxy '*' -fs http://127.0.0.1:18089/health >/dev/null; then break; fi
  sleep 1
done
curl --noproxy '*' -fs http://127.0.0.1:18089/health >/dev/null
export OD_PANEL_QWEN=yes
