package source

import "fmt"

func observeConfig(s ObserveSpec) PlatformObject {
	config := platformObject(s.target(), "v1", "ConfigMap", s.Name+"-config", nil)
	delete(config, "spec")
	config["immutable"] = true
	config["data"] = map[string]string{
		"prometheus.yml":   fmt.Sprintf(observePrometheusConfig, s.Name),
		"rules.yml":        observeRules,
		"alertmanager.yml": observeAlertmanagerConfig(s),
		"loki.yml":         observeLokiConfig,
		"datasources.yaml": fmt.Sprintf(observeDatasources, s.Name),
		"dashboards.yaml":  observeDashboards,
		"overview.json":    observeOverview,
	}
	return config
}

const observePrometheusConfig = `global:
  scrape_interval: 15s
  evaluation_interval: 15s
rule_files:
  - /etc/prometheus/rules.yml
alerting:
  alertmanagers:
    - static_configs:
        - targets: ["%[1]s-alertmanager:9093"]
scrape_configs:
  - job_name: opendevops
    scheme: http
    metrics_path: /metrics
    static_configs:
      - targets:
          - "%[1]s-prometheus:9090"
          - "%[1]s-alertmanager:9093"
          - "%[1]s-grafana:3000"
          - "%[1]s-loki:3100"
`

const observeRules = `groups:
  - name: opendevops
    rules:
      - alert: TargetDown
        expr: up == 0
        for: 2m
        labels:
          severity: critical
        annotations:
          summary: "Cannot scrape {{ $labels.instance }} for 2 minutes"
`

// One receiver fans out to all enabled integrations, using only mounted files.
func observeAlertmanagerConfig(s ObserveSpec) string {
	if s.SlackSecret == "" && s.TelegramSecret == "" {
		return `route:
  receiver: drop
receivers:
  - name: drop
`
	}
	config := `route:
  receiver: notify
  group_by: [alertname, instance]
receivers:
  - name: notify
`
	if s.SlackSecret != "" {
		config += `    slack_configs:
      - api_url_file: /etc/receivers/slack/webhook-url
        send_resolved: true
`
	}
	if s.TelegramSecret != "" {
		config += fmt.Sprintf(`    telegram_configs:
      - bot_token_file: /etc/receivers/telegram/bot-token
        chat_id: %d
        send_resolved: true
`, s.TelegramChatID)
	}
	return config
}

const observeLokiConfig = `auth_enabled: false
server:
  http_listen_port: 3100
common:
  instance_addr: 127.0.0.1
  path_prefix: /loki
  storage:
    filesystem:
      chunks_directory: /loki/chunks
      rules_directory: /loki/rules
  replication_factor: 1
  ring:
    kvstore:
      store: inmemory
schema_config:
  configs:
    - from: 2024-01-01
      store: tsdb
      object_store: filesystem
      schema: v13
      index:
        prefix: index_
        period: 24h
analytics:
  reporting_enabled: false
`

const observeDatasources = `apiVersion: 1
datasources:
  - name: Prometheus
    uid: prometheus
    type: prometheus
    access: proxy
    url: http://%[1]s-prometheus:9090
    isDefault: true
  - name: Loki
    uid: loki
    type: loki
    access: proxy
    url: http://%[1]s-loki:3100
`

const observeDashboards = `apiVersion: 1
providers:
  - name: OpenDevOps
    type: file
    options:
      path: /var/lib/grafana/dashboards
`

const observeOverview = `{
  "uid": "opendevops-overview",
  "title": "OpenDevOps Overview",
  "schemaVersion": 39,
  "time": {"from": "now-1h", "to": "now"},
  "refresh": "30s",
  "panels": [
    {
      "id": 1, "type": "timeseries", "title": "Target availability",
      "gridPos": {"x": 0, "y": 0, "w": 12, "h": 8},
      "datasource": {"type": "prometheus", "uid": "prometheus"},
      "fieldConfig": {"defaults": {"min": 0, "max": 1, "custom": {"lineInterpolation": "stepAfter"}}},
      "targets": [{"refId": "A", "expr": "up", "legendFormat": "{{instance}}"}]
    },
    {
      "id": 2, "type": "timeseries", "title": "Scrape duration",
      "gridPos": {"x": 12, "y": 0, "w": 12, "h": 8},
      "datasource": {"type": "prometheus", "uid": "prometheus"},
      "fieldConfig": {"defaults": {"unit": "s", "min": 0}},
      "targets": [{"refId": "A", "expr": "scrape_duration_seconds", "legendFormat": "{{instance}}"}]
    },
    {
      "id": 3, "type": "logs", "title": "Recent logs",
      "gridPos": {"x": 0, "y": 8, "w": 24, "h": 10},
      "datasource": {"type": "loki", "uid": "loki"},
      "targets": [{"refId": "A", "expr": "{service_name=~\".+\"}", "maxLines": 100}]
    }
  ]
}`
