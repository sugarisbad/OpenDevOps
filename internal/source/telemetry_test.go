package source

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestValidateEndpoint(t *testing.T) {
	for _, base := range []string{
		"https://metrics", "https://Metrics-2.example.org:443/", "https://192.0.2.1:65535",
		"https://[2001:db8::1]", "http://127.0.0.1", "http://127.0.0.1:1/", "http://[::1]:9090",
	} {
		if err := ValidateEndpoint(base); err != nil {
			t.Errorf("rejected %q: %v", base, err)
		}
	}
	for _, base := range []string{
		"", "//metrics", "https:metrics", "https://", "https://:443", "https:///metrics",
		"ftp://127.0.0.1", "http://localhost", "http://metrics", "http://127.0.0.2",
		"http://127.1", "http://[::ffff:127.0.0.1]", "http://[0:0:0:0:0:0:0:1]",
		"http://127.0.0.1.example.org", "http://127.0.0.1@metrics", "http://[127.0.0.1]",
		"https://@metrics", "https://private:password@metrics", "https://metrics/path",
		"https://metrics//", "https://metrics/%2F", "https://metrics?", "https://metrics/#",
		"https://metrics/?private", "https://metrics#private", "https://metrics:private",
		"https://metrics:", "https://metrics:0", "https://metrics:65536", "https://metrics:1:2",
		"https://[invalid]", "https://::1", "https://[::1]:", "https://[::1%25zone]",
		"https://999.0.0.1", "https://-metrics", "https://metrics-.org", "https://a..b",
		"https://a_b", "https://" + strings.Repeat("x", 64) + ".org",
		" https://metrics", "https://metrics ", "https://met\trics", "https://metrics\u00a0/",
	} {
		if err := ValidateEndpoint(base); err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("expected safe rejection for %q, got %v", base, err)
		}
	}
}

func TestTelemetryQueries(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "unrelated-key")
	t.Setenv("OPENDEVOPS_PROMETHEUS_TOKEN", "metrics-token")
	t.Setenv("OPENDEVOPS_LOKI_TOKEN", "logs-token")
	t.Setenv("OPENDEVOPS_GRAFANA_TOKEN", "annotations-token")
	start := time.Unix(1700000000, 123456789)
	for _, tc := range []struct {
		kind, path, auth string
		window           time.Duration
		maxResults       int
		query            url.Values
	}{
		{"prometheus", "/api/v1/query_range", "Bearer metrics-token", time.Minute, 1, url.Values{
			"query": {`up{namespace="team-1",pod!=""}`}, "step": {"60"},
			"start": {"1700000000"}, "end": {"1700000060"}, "limit": {"1"},
		}},
		{"loki", "/loki/api/v1/query_range", "Bearer logs-token", time.Hour, 100, url.Values{
			"query": {`{namespace="team-1",pod!=""} |~ "(?i)error|fatal|panic"`}, "direction": {"backward"},
			"start": {"1700000000123456789"}, "end": {"1700003600123456789"}, "limit": {"100"},
		}},
		{"grafana", "/api/annotations", "Bearer annotations-token", 5 * time.Minute, 25, url.Values{
			"tags": {"namespace:team-1"}, "matchAny": {"false"},
			"from": {"1700000000123"}, "to": {"1700000300123"}, "limit": {"25"},
		}},
		{"grafana", "/api/annotations", "", time.Minute, 7, url.Values{
			"tags": {"namespace:team-1"}, "matchAny": {"false"},
			"from": {"1700000000123"}, "to": {"1700000060123"}, "limit": {"7"},
		}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			if tc.auth == "" {
				t.Setenv("OPENDEVOPS_GRAFANA_TOKEN", "")
			}
			const body = " raw response\n"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.ContentLength != 0 || r.URL.Path != tc.path ||
					!reflect.DeepEqual(r.URL.Query(), tc.query) {
					t.Error("unexpected telemetry request or scope")
				}
				if r.Header.Get("Authorization") != tc.auth || len(r.Header.Values("Authorization")) > 1 ||
					r.Header.Values("Proxy-Authorization") != nil || r.Header.Values("Cookie") != nil {
					t.Error("unexpected credentials")
				}
				r.Header.Del("Authorization")
				for _, values := range r.Header {
					if s := strings.Join(values, " "); strings.Contains(s, "-token") || strings.Contains(s, "unrelated-key") {
						t.Error("credential outside Authorization header")
					}
				}
				io.WriteString(w, body)
			}))
			defer server.Close()
			got, err := Telemetry(t.Context(), tc.kind, server.URL+"/", "team-1", start, start.Add(tc.window), tc.maxResults)
			if err != nil || got != body {
				t.Fatalf("unexpected telemetry result: %v", err)
			}
		})
	}
}

func TestTelemetryRejectsInvalidChecksBeforeIO(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("invalid check reached server")
	}))
	defer server.Close()
	start := time.Now()
	for _, tc := range []struct {
		kind, base, namespace string
		window                time.Duration
		maxResults            int
	}{
		{"Prometheus", server.URL, "team", time.Minute, 10},
		{"loki", server.URL + "/?private", "team", time.Minute, 10},
		{"loki", server.URL, "", time.Minute, 10},
		{"prometheus", server.URL, `team",pod="other`, time.Minute, 10},
		{"grafana", server.URL, "team", -time.Minute, 10},
		{"grafana", server.URL, "team", 0, 10},
		{"loki", server.URL, "team", time.Minute + time.Nanosecond, 10},
		{"prometheus", server.URL, "team", 61 * time.Minute, 10},
		{"loki", server.URL, "team", time.Minute, 0},
		{"grafana", server.URL, "team", time.Minute, 101},
	} {
		got, err := Telemetry(t.Context(), tc.kind, tc.base, tc.namespace, start, start.Add(tc.window), tc.maxResults)
		if got != "" || err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("expected safe validation error for %+v, got %v", tc, err)
		}
	}
}

func TestTelemetryResponseBoundsAndErrors(t *testing.T) {
	t.Setenv("OPENDEVOPS_LOKI_TOKEN", "private-token")
	start := time.Now()
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"at limit", 200, strings.Repeat("x", 2<<20)},
		{"overflow", 200, strings.Repeat("x", 2<<20) + "x"},
		{"truncated", 200, "private-partial"},
		{"created", 201, "private-body"},
		{"redirect", 307, "private-body"},
		{"unavailable", 503, "private-body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) > 1 {
					t.Error("retried or followed redirect")
					return
				}
				if tc.name == "truncated" {
					w.Header().Set("Content-Length", "100")
				}
				if tc.code == 307 {
					w.Header().Set("Location", "/private-location")
				}
				w.WriteHeader(tc.code)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			got, err := Telemetry(t.Context(), "loki", server.URL, "private-team", start, start.Add(time.Minute), 10)
			if calls.Load() != 1 {
				t.Fatal("expected exactly one request")
			}
			if tc.name == "at limit" {
				if err != nil || got != tc.body {
					t.Fatalf("expected complete 2 MiB response: %v", err)
				}
			} else if err == nil || got != "" || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), server.URL) {
				t.Fatalf("expected safe error without partial data, got %v", err)
			}
		})
	}
}

func TestTelemetryTransportError(t *testing.T) {
	t.Setenv("OPENDEVOPS_PROMETHEUS_TOKEN", "private-token")
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	start := time.Now()
	got, err := Telemetry(t.Context(), "prometheus", server.URL, "private-team", start, start.Add(time.Minute), 10)
	if err == nil || got != "" || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), server.URL) {
		t.Fatalf("expected safe connection error, got %v", err)
	}
}

func TestTelemetryContext(t *testing.T) {
	t.Setenv("OPENDEVOPS_GRAFANA_TOKEN", "")
	for _, want := range []error{context.Canceled, context.DeadlineExceeded} {
		t.Run(want.Error(), func(t *testing.T) {
			timeout := 5 * time.Second
			if want == context.DeadlineExceeded {
				timeout = 250 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			defer cancel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, "partial")
				w.(http.Flusher).Flush()
				if want == context.Canceled {
					cancel()
				}
				select {
				case <-r.Context().Done():
				case <-time.After(5 * time.Second):
					t.Error("server request not canceled")
				}
			}))
			defer server.Close()
			start := time.Now()
			got, err := Telemetry(ctx, "grafana", server.URL, "team", start, start.Add(time.Minute), 10)
			if got != "" || !errors.Is(err, want) {
				t.Fatalf("wanted %v without partial data, got %v", want, err)
			}
		})
	}
}
