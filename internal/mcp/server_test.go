package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

var testTools = []Tool{{Name: "inspect", Description: "Inspect local state", Checks: []string{"git", "docker"}}}

const (
	initLine    = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"client","version":"1"},"_meta":{}}}` + "\n"
	initialized = `{"jsonrpc":"2.0","method":"notifications/initialized","params":{"_meta":{}}}` + "\n"
	handshake   = initLine + initialized
	callLine    = `{"jsonrpc":"2.0","id":"42","method":"tools/call","params":{"name":"inspect","arguments":{"checks":["docker","git"]},"_meta":{"progressToken":7,"key":"secret"}}}` + "\n"
)

type reply struct {
	JSONRPC string              `json:"jsonrpc"`
	ID      any                 `json:"id"`
	Result  object              `json:"result"`
	Error   *struct{ Code int } `json:"error"`
}

func run(t *testing.T, input string, call Handler) []reply {
	t.Helper()
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := Serve(ctx, strings.NewReader(input), &out, "1.9.0", testTools, call); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "secret") {
		t.Fatal("leaked private data")
	}
	var replies []reply
	for out.Len() != 0 {
		line, err := out.ReadBytes('\n')
		var r reply
		if err != nil || len(line) > 16<<10 || json.Unmarshal(line, &r) != nil ||
			r.JSONRPC != "2.0" || (r.Error == nil) == (r.Result == nil) {
			t.Fatalf("invalid response (%d bytes)", len(line))
		}
		replies = append(replies, r)
	}
	return replies
}

func TestNegotiation(t *testing.T) {
	for _, protocol := range []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05", "future"} {
		replies := run(t, strings.Replace(initLine, "2025-11-25", protocol, 1), nil)
		want := protocol
		if protocol == "future" {
			want = "2025-11-25"
		}
		if len(replies) != 1 || !reflect.DeepEqual(replies[0].Result, object{
			"protocolVersion": want, "capabilities": object{"tools": object{}},
			"serverInfo": object{"name": "opendevops", "version": "1.9.0"},
		}) {
			t.Fatalf("%s: %+v", protocol, replies)
		}
	}
}

func TestBlockedClientRespectsCancellation(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, strings.NewReader(initLine), writer, "1", testTools, nil) }()
	// Read one byte and leave the rest of the response blocked in Write.
	if _, err := reader.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server blocked on client output")
	}
}

func TestLifecycleAndSchema(t *testing.T) {
	input := initialized + `{"jsonrpc":"2.0","id":0,"method":"ping"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
` + initLine + callLine + initialized + `{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"_meta":{}}}
{"jsonrpc":"2.0","id":4,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}
{"jsonrpc":"2.0","id":5,"method":"secret"}
{"jsonrpc":"2.0","method":"unknown"}
`
	r := run(t, input, nil)
	if len(r) != 7 || r[0].Result == nil || r[1].Error == nil || r[2].Result == nil ||
		r[3].Error == nil || r[5].Error == nil || r[6].Error == nil || r[6].Error.Code != -32601 {
		t.Fatalf("unexpected lifecycle: %+v", r)
	}
	var want object
	if err := json.Unmarshal([]byte(`{"tools":[{"name":"inspect","description":"Inspect local state","inputSchema":{
		"type":"object","additionalProperties":false,"required":["checks"],"properties":{
		"checks":{"type":"array","minItems":1,"maxItems":2,"uniqueItems":true,
		"items":{"type":"string","enum":["git","docker"]}}}}}]}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r[4].Result, want) {
		t.Fatalf("unexpected tools: %v", r[4].Result)
	}
}

func TestToolResultDrainsOnEOF(t *testing.T) {
	const result = "{\n  \"ok\": true\n}"
	r := run(t, handshake+strings.TrimSuffix(callLine, "\n"), func(ctx context.Context, name string, checks []string) (string, error) {
		if name != "inspect" || !slices.Equal(checks, []string{"docker", "git"}) || ctx.Err() != nil {
			t.Errorf("unexpected call: %s %v %v", name, checks, ctx.Err())
		}
		return result, nil
	})
	if len(r) != 2 || r[1].ID != "42" || r[1].Result["isError"] != false ||
		!reflect.DeepEqual(r[1].Result["content"], []any{object{"type": "text", "text": result}}) {
		t.Fatalf("unexpected call result: %+v", r)
	}
}

func TestInvalidRequestsNeverCallHandler(t *testing.T) {
	bad := []string{
		`[{"jsonrpc":"2.0","id":2,"method":"ping"}]`, `{`, `null`, `{} {}`, `{"jsonrpc":"2.0","id":2,"method":[]}`,
		strings.Replace(callLine, `"id":"42"`, `"id":2,"id":"42"`, 1),
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
	}
	for _, id := range []string{`null`, `false`, `{}`, `[]`, `1.2`, `1e100`, `""`, `"secret\n"`, `9223372036854775808`} {
		bad = append(bad, strings.Replace(callLine, `"42"`, id, 1))
	}
	for _, params := range []string{
		`null`, `[]`, `{}`, `{"name":"secret","arguments":{"checks":["git"]}}`,
		`{"name":"inspect","arguments":{"checks":["git"]},"_meta":[]}`,
		`{"name":"inspect","arguments":{"checks":["git"]},"_meta":{"x":1,"x":2}}`,
		`{"name":"inspect","arguments":{"checks":["git"]},"other":true}`,
		`{"name":"inspect","name":"inspect","arguments":{"checks":["git"]}}`,
	} {
		bad = append(bad, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":%s}`, params))
	}
	for _, args := range []string{
		`null`, `[]`, `{}`, `{"Checks":["git"]}`, `{"checks":"git"}`, `{"checks":[]}`, `{"checks":[null]}`,
		`{"checks":["git","git"]}`, `{"checks":["git","docker","git"]}`, `{"checks":["secret"]}`,
		`{"checks":["git"],"extra":1}`, `{"checks":["git"],"ch\u0065cks":["docker"]}`,
	} {
		bad = append(bad, strings.Replace(callLine, `{"checks":["docker","git"]}`, args, 1))
	}
	for _, line := range bad {
		r := run(t, handshake+line, func(context.Context, string, []string) (string, error) {
			t.Error("called handler for malformed request")
			return `{}`, nil
		})
		if len(r) != 2 || r[1].Error == nil {
			t.Errorf("accepted %s", line)
		}
	}
}

func TestCancellationAndBusy(t *testing.T) {
	input := handshake + callLine + `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":42}}
{"jsonrpc":"2.0","id":2,"method":"ping"}
` + strings.Replace(callLine, `"42"`, `3`, 1) + `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"42","reason":"secret","_meta":{}}}
`
	cancelled := false
	r := run(t, input, func(ctx context.Context, _ string, _ []string) (string, error) {
		<-ctx.Done()
		cancelled = errors.Is(ctx.Err(), context.Canceled)
		return `{"secret":true}`, nil
	})
	if !cancelled || len(r) != 3 || r[1].ID != float64(2) || r[1].Result == nil ||
		r[2].ID != float64(3) || r[2].Error == nil || r[2].Error.Code != -32000 {
		t.Fatalf("unexpected replies: %+v", r)
	}
}

type blockingConsole struct {
	io.Reader
	release chan struct{}
}

func (c blockingConsole) Close() error {
	<-c.release
	return nil
}

func TestParentInterruptsStdin(t *testing.T) {
	in, w := io.Pipe()
	defer w.Close()
	console := blockingConsole{in, make(chan struct{})}
	defer close(console.release)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, console, io.Discard, "1", nil, nil) }()
	if _, err := io.WriteString(w, `{"jsonrpc":`); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("blocked waiting for stdin")
	}
}

func TestResponseBoundsAndErrors(t *testing.T) {
	for _, tc := range []struct {
		text string
		err  error
	}{
		{`{"secret":true}`, errors.New("secret")},
		{"secret", nil},
		{`"secret` + strings.Repeat("x", 16<<10) + `"`, nil},
		{`"secret` + strings.Repeat("<", 4000) + `"`, nil}, // expands during wire encoding
	} {
		r := run(t, handshake+callLine, func(context.Context, string, []string) (string, error) { return tc.text, tc.err })
		if len(r) != 2 || r[1].ID != "42" || (r[1].Error == nil && r[1].Result["isError"] != true) {
			t.Fatalf("missing error response: %+v", r)
		}
	}
}

func TestInputLimits(t *testing.T) {
	const ping = `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	line := ping + strings.Repeat(" ", (16<<10)-len(ping))
	if got := run(t, line+"\r\n", nil); len(got) != 1 || got[0].Result == nil {
		t.Fatalf("did not accept maximum length line: %v", got)
	}
	for _, input := range []string{line + " \n", strings.Repeat(initialized, 256) + ping} {
		var out bytes.Buffer
		if err := Serve(t.Context(), strings.NewReader(input), &out, "1", nil, nil); err == nil || out.Len() != 0 {
			t.Fatalf("expected limit error, got %v and %d output bytes", err, out.Len())
		}
	}
}
