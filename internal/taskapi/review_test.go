package taskapi

import (
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIndependentReview(t *testing.T) {
	reviewer := strings.Repeat("e", 64)
	makeServer := func() *Server {
		s, e := New("127.0.0.1:8787", false, io.MultiReader(accounts(), strings.NewReader("\ndemo approver "+digest(reviewer))))
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := makeServer()
	path := filepath.Join(t.TempDir(), "audit")
	j, e := s.attach(path, true)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	s.now = func() time.Time { return now }
	payload := func(args ...string) string { b, _ := json.Marshal(args); return string(b) }
	h := digest("synthetic")
	body := payload("iac", h)
	call(t, s, operator, "submit", `["iac"]`, 400)
	call(t, s, reviewer, "submit", body, 403)
	submit := func() string {
		var task Task
		if json.Unmarshal([]byte(call(t, s, operator, "submit", body, 200)), &task) != nil || task.State != "pending" {
			t.Fatal("pending")
		}
		return task.ID
	}
	id := submit()
	approval := func() string { return payload(id, "iac", h, "operator") }
	call(t, s, runner, "claim", body, 204)
	for _, key := range []string{operator, viewer, runner, other} {
		call(t, s, key, "approve", approval(), 403)
	}
	for _, bad := range []string{payload(id, "ansible", h, "operator"), payload(id, "iac", digest("changed"), "operator"), payload(id, "iac", h, "advisor")} {
		call(t, s, reviewer, "approve", bad, 409)
	}
	call(t, s, reviewer, "approve", approval(), 200)
	call(t, s, reviewer, "approve", approval(), 409)
	call(t, s, runner, "claim", payload("iac", digest("changed")), 204)
	call(t, s, runner, "claim", body, 200)
	call(t, s, runner, "claim", body, 204)
	id = submit()
	call(t, s, reviewer, "approve", approval(), 200)
	now = now.Add(time.Minute)
	call(t, s, runner, "claim", body, 204)
	id = submit()
	call(t, s, reviewer, "cancel", payload(id), 200)
	call(t, s, reviewer, "approve", approval(), 409)
	id = submit()
	call(t, s, reviewer, "approve", approval(), 200)
	j.close()
	if _, e = newBroker(t).attach(path, false); e == nil {
		t.Fatal("downgrade")
	}
	s = makeServer()
	j, e = s.attach(path, false)
	if e != nil {
		t.Fatal(e)
	}
	defer j.close()
	call(t, s, runner, "claim", body, 204)
	call(t, s, reviewer, "approve", approval(), 409)
	if !strings.Contains(call(t, s, viewer, "history", "[]", 200), h) {
		t.Fatal("audit")
	}
}
