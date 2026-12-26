#!/usr/bin/env bash
# Runs only on the isolated observe runner, after its signed image test.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && $KUBECONFIG == "$OBSERVE_TEST_DIR/kubeconfig" ]]
[[ $(kubectl config current-context) == kind-opendevops-observe ]]
cd "$OBSERVE_TEST_DIR"
curl -fsSL --retry 3 https://github.com/istio/istio/releases/download/1.32.2/istio-1.32.2-linux-amd64.tar.gz -o mesh.tar.gz
echo 'a9aedb1cc3ba5fb70bad60cc18799711ef3d7f51ddd1ab4c89b7c15cc375ff11  mesh.tar.gz' | sha256sum -c -
tar xzf mesh.tar.gz
./istio-1.32.2/bin/istioctl install --set profile=minimal -y
curl -fsSL --retry 3 https://github.com/prometheus-community/helm-charts/releases/download/kube-state-metrics-9.2.0/kube-state-metrics-9.2.0.tgz -o ksm.tgz
echo 'd20822510b6199301adee2687163e22e7e81f68b845289ccb11f66a296e43a78  ksm.tgz' | sha256sum -c -
helm install ksm ./ksm.tgz --set fullnameOverride=ksm --set 'collectors={pods,replicasets}' --wait
kubectl create namespace demo
kubectl label namespace demo istio-injection=enabled
digest=$(sha256sum release-check/artifact | cut -d' ' -f1)
kubectl -n demo create deployment api --image="registry.test/demo@sha256:$digest" --port=8080
kubectl -n demo expose deployment api --port=8080 --name=api
kubectl -n demo rollout status deployment/api --timeout=180s
ip=$(kubectl -n demo get svc api -o jsonpath='{.spec.clusterIP}')
kubectl -n demo port-forward deployment/api 19091:15090 >proxy.log 2>&1 &
proxy=$!
kubectl port-forward service/ksm 19092:8080 >ksm.log 2>&1 &
ksm=$!
trap 'kill "$proxy" "$ksm" || true' EXIT
cp release-check/prometheus.rules.yml.example mesh.yml
cat >scrape.yml <<'EOF'
global:
  scrape_interval: 2s
  evaluation_interval: 2s
rule_files: [/tmp/mesh.yml]
scrape_configs:
- job_name: istio
  metrics_path: /stats/prometheus
  static_configs:
  - targets: ['127.0.0.1:19091']
- job_name: ksm
  static_configs:
  - targets: ['127.0.0.1:19092']
EOF
chmod 644 scrape.yml mesh.yml
docker run -d --name mesh-prom --network host -v "$PWD/mesh.yml:/tmp/mesh.yml:ro" -v "$PWD/scrape.yml:/tmp/scrape.yml:ro" docker.io/prom/prometheus@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c --config.file=/tmp/scrape.yml --web.listen-address=127.0.0.1:19093
for i in {1..30}; do
  for path in healthz failure; do
    code=$(docker exec opendevops-observe-control-plane curl -sS --max-time 4 -o /dev/null -w '%{http_code}' "http://$ip:8080/$path")
    [[ "$path:$code" == healthz:200 || "$path:$code" == failure:503 ]]
  done
  sleep 1
done
python3 - <<'PY'
import json, math, urllib.request
for metric in ("error_ratio","latency_seconds","restarts_total"):
    name = "od_istio_" + metric
    rows = json.load(urllib.request.urlopen("http://127.0.0.1:19093/api/v1/query?query="+name,timeout=5))["data"]["result"]
    print(name,rows)
    assert len(rows)==1 and rows[0]["metric"]==dict(__name__=name,profile="istio",namespace="demo",deployment="api")
    value=float(rows[0]["value"][1])
    assert math.isfinite(value) and (0.4 < value < 0.6 if metric=="error_ratio" else value>=0)
PY
docker stop mesh-prom