package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRegionalAgentOffline(t *testing.T) {
	isolatedConfig(t)
	for _, file := range []string{"ru-release", "ru-selectel"} {
		path := "../../examples/cloud/" + file + ".json"
		native, _ := compatRun(t, []string{"ru", "inspect", "--snapshot", path}, "", 0)
		out, _ := compatRun(t, []string{"chat", "--agent", "--provider", "offline", "--regional-snapshot", path, "Разбери релиз"}, "yes\n", 0)
		_, want, _ := strings.Cut(native, "\n")
		_, got, _ := strings.Cut(out, "\n")
		if got != want || !strings.Contains(got, "gitflic.pipeline") {
			t.Fatalf("mismatch: %s vs %s", got, want)
		}
	}
	args := []string{"chat", "--agent", "--provider", "offline", "--regional-snapshot", "unreadable"}
	_, prompts := compatRun(t, append(args, "check"), "no\n", 2)
	if !strings.Contains(prompts, "cancelled") || strings.Contains(prompts, "unreadable") {
		t.Fatal(prompts)
	}
	for _, flag := range []string{"--saved", "--save", "--context=prod", "--regional-snapshot="} {
		_, p := compatRun(t, append(args, flag, "check"), "yes\n", 2)
		if strings.Contains(p, "Type yes") {
			t.Fatal("mixed scope")
		}
	}
}

func TestRegionalAgentModel(t *testing.T) {
	isolatedConfig(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content string }
			Tools    []json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 2 {
			t.Error("bad request")
			return
		}
		input := body.Messages[1].Content
		for _, private := range []string{"registry.example", "192.0.2.1", "examples/", "demo", "sha256:", strings.Repeat("a", 20), strings.Repeat("b", 40), "ImagePullBackOff"} {
			if strings.Contains(input, private) {
				t.Error("leaked local evidence")
			}
		}
		n := calls.Add(1)
		if n == 3 {
			if len(body.Tools) != 0 || !strings.Contains(input, "gitflic.pipeline=failed") || !strings.Contains(input, "pods.container=image_pull_failed") {
				t.Error("missing scoped evidence")
			}
			io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Verify pull access."}}]}`)
			return
		}
		if len(body.Tools) != 1 || strings.Contains(string(body.Tools[0]), "start_workflow") {
			t.Error("unsafe tool catalog")
			return
		}
		args := `{"checks":["release_pipeline"]}`
		if n == 2 {
			if !strings.Contains(input, "gitflic.pipeline=failed") || strings.Contains(input, "pods.container") || strings.Contains(string(body.Tools[0]), "release_pipeline") {
				t.Error("incorrect stage boundary")
			}
			args = `{"checks":["release_workload","release_cluster"]}`
		}
		fmt.Fprintf(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"inspect","arguments":%q}}]}}]}`, args)
	}))
	defer server.Close()
	t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test")
	t.Setenv("OPENDEVOPS_LOCAL_URL", server.URL+"/v1")
	args := []string{"chat", "--provider", "local", "--agent", "--regional-snapshot", "../../examples/cloud/ru-release.json", "Investigate release"}
	compatRun(t, args, "no\n", 2)
	if calls.Load() != 0 {
		t.Fatal("request before approval")
	}
	out, p := compatRun(t, args, "yes\n", 0)
	if calls.Load() != 3 || !strings.Contains(out, "Verify pull access.") || strings.Count(p, "Type yes") != 1 {
		t.Fatal(out, p)
	}
}

func TestRegionalAgentRejectsOutOfScope(t *testing.T) {
	for _, kind := range []string{"docker", "release_cluster", "release_pipeline"} {
		t.Run(kind, func(t *testing.T) {
			isolatedConfig(t)
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) > 2 {
					t.Error("continued after invalid request")
					http.Error(w, "stop", 400)
					return
				}
				args := fmt.Sprintf(`{"checks":[%q]}`, kind)
				fmt.Fprintf(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"inspect","arguments":%q}}]}}]}`, args)
			}))
			defer server.Close()
			t.Setenv("OPENDEVOPS_LOCAL_MODEL", "test")
			t.Setenv("OPENDEVOPS_LOCAL_URL", server.URL+"/v1")
			out, p := compatRun(t, []string{"chat", "--provider", "local", "--agent", "--regional-snapshot", "../../examples/cloud/ru-release.json", "Investigate release"}, "yes\n", 2)
			want := int32(2)
			if kind == "docker" {
				want = 1
			}
			if calls.Load() != want || !strings.Contains(out, "gitflic.pipeline: failed") || !strings.Contains(p, "regional") {
				t.Fatal(out, p)
			}
		})
	}
}
