package advisor

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type triageTransport struct {
	dest  *url.URL
	inner http.RoundTripper
}

func (t triageTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Host = r.URL.Host
	r.URL.Host = t.dest.Host
	return t.inner.RoundTrip(r)
}
func TestRegionalTriageTLS(t *testing.T) {
	t.Setenv("OPENDEVOPS_GIGACHAT_ACCESS", "canary")
	t.Setenv("OPENDEVOPS_YC_IAM", "canary")
	for _, provider := range []string{"yandexgpt", "gigachat"} {
		folder := ""
		if provider == "yandexgpt" {
			folder = strings.Repeat("a", 20)
		}
		for _, mode := range []string{"ok", "tool", "refused", "wrong", "redirect", "denied"} {
			t.Run(provider+"-"+mode, func(t *testing.T) {
				calls := 0
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls++
					body, _ := io.ReadAll(r.Body)
					if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer canary" || strings.Contains(string(body), "canary") || !strings.Contains(string(body), "CI002") {
						t.Error("unexpected request")
					}
					if mode == "redirect" {
						http.Redirect(w, r, "/other", 307)
						return
					}
					answer := "CI002"
					if mode == "wrong" {
						answer = "CANARY"
					}
					if provider == "yandexgpt" {
						if r.Host != "llm.api.cloud.yandex.net" || r.URL.Path != "/foundationModels/v1/completion" {
							t.Error("YC endpoint")
						}
						status := "ALTERNATIVE_STATUS_FINAL"
						if mode == "tool" {
							status = "ALTERNATIVE_STATUS_TOOL_CALLS"
						}
						if mode == "refused" {
							status = "ALTERNATIVE_STATUS_CONTENT_FILTER"
						}
						fmt.Fprintf(w, `{"result":{"alternatives":[{"status":"%s","message":{"role":"assistant","text":"%s"}}],"usage":{"completionTokens":"4"}}}`, status, answer)
					} else {
						if r.Host != "api.giga.chat" || r.URL.Path != "/v1/chat/completions" {
							t.Error("GigaChat endpoint")
						}
						finish := "stop"
						if mode == "tool" {
							finish = "function_call"
						}
						if mode == "refused" {
							finish = "blacklist"
						}
						fmt.Fprintf(w, `{"choices":[{"finish_reason":"%s","message":{"role":"assistant","content":"%s"}}],"usage":{"completion_tokens":4}}`, finish, answer)
					}
				}))
				defer srv.Close()
				dest, _ := url.Parse(srv.URL)
				v, e := rankRules(t.Context(), provider, folder, "", "", []string{"CI002", "ANS001"}, func(string) bool { return mode != "denied" }, triageTransport{dest, srv.Client().Transport})
				if mode == "denied" {
					if calls != 0 || e == nil {
						t.Fatal("denial")
					}
					return
				}
				if e != nil || calls != 1 || (v.Priority == "CI002") != (mode == "ok") || v.Priority == "CANARY" {
					t.Fatal(v, e, calls)
				}
			})
		}
	}
}
func TestTriageNoFallback(t *testing.T) {
	if _, e := RankRules(t.Context(), "local", "", "http://127.0.0.1:1/v1", "demo", []string{"CI002", "secret"}, func(string) bool { t.Fatal("unknown ID sent"); return true }); e == nil {
		t.Fatal("accepted")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("credentials")
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"CI002","tool_calls":[{}]}}]}`)
	}))
	defer srv.Close()
	r, e := RankRules(t.Context(), "local", "", srv.URL+"/v1", "demo", []string{"CI002", "ANS001"}, func(string) bool { return true })
	if e != nil || r.State != "rejected" {
		t.Fatal(r, e)
	}
}
