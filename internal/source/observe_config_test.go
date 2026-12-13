package source

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestObserveConfigStack(t *testing.T) {
	config := observeConfig(ObserveSpec{Namespace: "demo", Name: "watch"})
	meta := config["metadata"].(PlatformObject)
	if _, hasSpec := config["spec"]; hasSpec || config["apiVersion"] != "v1" || config["kind"] != "ConfigMap" ||
		config["immutable"] != true || meta["namespace"] != "demo" || meta["name"] != "watch-config" {
		t.Fatal("expected an immutable, namespaced ConfigMap without a spec")
	}
	data := config["data"].(map[string]string)
	if len(data) != 7 {
		t.Fatalf("got %d files, want 7", len(data))
	}
	notify, scrape, ok := strings.Cut(data["prometheus.yml"], "scrape_configs:")
	if !ok || !strings.Contains(notify, "/etc/prometheus/rules.yml") || !strings.Contains(notify, "watch-alertmanager:9093") ||
		!strings.Contains(data["rules.yml"], "expr: up == 0") {
		t.Fatal("expected a target-down rule routed to the stack's Alertmanager")
	}
	for _, want := range []string{"scheme: http", "metrics_path: /metrics", "watch-prometheus:9090",
		"watch-alertmanager:9093", "watch-grafana:3000", "watch-loki:3100"} {
		if !strings.Contains(scrape, want) {
			t.Errorf("missing scrape setting %q", want)
		}
	}
	for _, want := range []string{"auth_enabled: false", "reporting_enabled: false", "path_prefix: /loki",
		"replication_factor: 1", "store: inmemory", "store: tsdb", "object_store: filesystem", "schema: v13", "period: 24h"} {
		if !strings.Contains(data["loki.yml"], want) {
			t.Errorf("missing Loki setting %q", want)
		}
	}
}

func TestObserveConfigReceivers(t *testing.T) {
	for _, tc := range []struct {
		name, slack, telegram string
		chatID                int64
	}{
		{"drop", "", "", 0},
		{"slack", "slack-ref", "", 0},
		{"telegram", "", "telegram-ref", -1001234567890},
		{"both", "slack-ref", "telegram-ref", -1001234567890},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := observeConfig(ObserveSpec{Name: "watch", Namespace: "demo", AdminSecret: "admin-ref",
				SlackSecret: tc.slack, TelegramSecret: tc.telegram, TelegramChatID: tc.chatID})
			data := config["data"].(map[string]string)
			for file, text := range data {
				if strings.Contains(text, "-ref") || strings.Contains(text, "api_url:") || strings.Contains(text, "bot_token:") ||
					file != "alertmanager.yml" && strings.Contains(text, "/etc/receivers/") {
					t.Errorf("unexpected credential reference in %s", file)
				}
			}
			cfg := data["alertmanager.yml"]
			receiver := "notify"
			if tc.name == "drop" {
				receiver = "drop"
			}
			if !strings.Contains(cfg, "receiver: "+receiver) || !strings.Contains(cfg, "- name: "+receiver) ||
				strings.Contains(cfg, "slack_configs:") != (tc.slack != "") ||
				strings.Contains(cfg, "api_url_file: /etc/receivers/slack/webhook-url") != (tc.slack != "") ||
				strings.Contains(cfg, "telegram_configs:") != (tc.telegram != "") ||
				strings.Contains(cfg, "bot_token_file: /etc/receivers/telegram/bot-token") != (tc.telegram != "") ||
				strings.Contains(cfg, "chat_id: -1001234567890") != (tc.telegram != "") {
				t.Fatal("incorrect routing or receiver files")
			}
		})
	}
}

func TestObserveConfigGrafana(t *testing.T) {
	data := observeConfig(ObserveSpec{Name: "monitor"})["data"].(map[string]string)
	var dashboard struct {
		UID    string
		Panels []struct {
			Datasource struct{ UID string }
			Targets    []struct{ Expr string }
		}
	}
	if err := json.Unmarshal([]byte(data["overview.json"]), &dashboard); err != nil {
		t.Fatal(err)
	}
	if dashboard.UID != "opendevops-overview" || !strings.Contains(data["dashboards.yaml"], "path: /var/lib/grafana/dashboards") {
		t.Fatal("overview dashboard is not provisioned at the expected location")
	}
	used := map[string]bool{}
	for _, panel := range dashboard.Panels {
		if len(panel.Targets) == 0 || panel.Targets[0].Expr == "" {
			t.Fatal("missing panel query")
		}
		used[panel.Datasource.UID] = true
	}
	for uid, address := range map[string]string{"prometheus": "monitor-prometheus:9090", "loki": "monitor-loki:3100"} {
		if !used[uid] || !strings.Contains(data["datasources.yaml"], "uid: "+uid) ||
			!strings.Contains(data["datasources.yaml"], "url: http://"+address) {
			t.Errorf("missing dashboard or datasource wiring for %s", uid)
		}
	}
}
