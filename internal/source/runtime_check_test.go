package source

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"text/template"
	"time"
)

func TestHostRuntime(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ k, raw, want string }{
		{"certificate", "notAfter=Jan  2 00:00:00 2026 GMT", "expires_soon"},
		{"certificate", "notAfter=Jan  1 00:00:00 2026 GMT", "expired"},
		{"certificate", "notAfter=Mar  1 00:00:00 2026 GMT", "ok"},
		{"memory", "MemTotal: 100 kB\nMemAvailable: 9 kB", "low_available_memory"},
		{"memory", "MemAvailable: 10 kB\nMemTotal: 100 kB", "ok"},
		{"service", "ActiveState=failed\nLoadState=loaded", "LNX001"},
	} {
		r, e := HostEvidence(tc.k, tc.raw, now)
		if e != nil || r.State != tc.want {
			t.Fatal(tc, r, e)
		}
	}
	for _, raw := range []string{"MemTotal: 0 kB", "MemTotal: 3 kB\nMemAvailable: 4 kB", "MemTotal: 1 kB\nMemTotal: 1 kB", "SECRET_CANARY"} {
		if _, err := HostEvidence("memory", raw, now); err == nil {
			t.Fatal("invalid memory accepted")
		}
	}
}
func TestRuntimeSSH(t *testing.T) {
	s := mockSSH(t)
	s.Service = "demo.crt"
	for kind, want := range map[string]string{"certificate": "LC_ALL=C /usr/bin/openssl x509 -noout -enddate -in /etc/ssl/certs/demo.crt", "memory": "LC_ALL=C /usr/bin/grep -E '^(MemTotal|MemAvailable):' /proc/meminfo"} {
		raw, err := SSH(t.Context(), kind, s)
		var args []string
		if err != nil || json.Unmarshal([]byte(raw), &args) != nil || len(args) == 0 || args[len(args)-1] != want {
			t.Fatal(kind, err)
		}
	}
	for _, name := range []string{"../demo.crt", "demo;id.pem", "a.key", "--help.pem", "a b.crt"} {
		s.Service = name
		if s.Validate("certificate") == nil {
			t.Fatal(name)
		}
	}
}
func TestComposeEvidence(t *testing.T) {
	b, e := os.ReadFile("../../examples/cloud/compose-check.json")
	if e != nil {
		t.Fatal(e)
	}
	raw := string(b)
	ids := []string{strings.Repeat("a", 64), strings.Repeat("b", 64)}
	r, e := ComposeEvidence(raw, ids)
	if e != nil || len(r) != 2 || r[0].Health != "unhealthy" || r[1].Networks != 0 || len(r[1].Signals) != 2 {
		t.Fatal(r, e)
	}
	for _, v := range []string{strings.Replace(raw, "demo", "other", 1), strings.ReplaceAll(raw, ids[1], ids[0]), raw + "{}", "[]"} {
		if _, err := ComposeEvidence(v, nil); err == nil {
			t.Fatal("invalid project accepted")
		}
	}
	if _, e := ComposeArgs("test", []string{"--help"}); e == nil {
		t.Fatal("argument accepted")
	}
	args, e := ComposeArgs("test", ids)
	if e != nil || args[4] != "--format" {
		t.Fatal(e)
	}
	tpl := template.Must(template.New("inspect").Option("missingkey=error").Funcs(template.FuncMap{"json": func(v any) string { b, _ := json.Marshal(v); return string(b) }}).Parse(args[5]))
	var obj any
	if json.Unmarshal([]byte(`{"Id":"`+ids[0]+`","Config":{"Env":["CANARY"],"Labels":{"com.docker.compose.project":"demo","com.docker.compose.service":"web"}},"State":{"Status":"running","Health":{"Status":"healthy","Log":"CANARY"}},"RestartCount":0,"NetworkSettings":{"Networks":{"demo":{"id":"CANARY"}}}}`), &obj) != nil {
		t.Fatal("fixture")
	}
	var out bytes.Buffer
	if tpl.Execute(&out, obj) != nil || strings.Contains(out.String(), "CANARY") {
		t.Fatal("unsafe projection")
	}
	if _, e := ComposeEvidence("["+out.String()+"]", ids[:1]); e != nil {
		t.Fatal(e)
	}

	delete(obj.(map[string]any)["State"].(map[string]any), "Health")
	out.Reset()
	if err := tpl.Execute(&out, obj); err != nil {
		t.Fatal(err)
	}
	result, err := ComposeEvidence("["+out.String()+"]", ids[:1])
	if err != nil || result[0].Health != "unconfigured" {
		t.Fatal(result, err)
	}
}
