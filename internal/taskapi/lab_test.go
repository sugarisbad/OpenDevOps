package taskapi

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLabScope(t *testing.T) {
	const ns = "11111111-1111-1111-1111-111111111111"
	const uid = "22222222-2222-2222-2222-222222222222"
	const doc = `{"kind":"Deployment","apiVersion":"apps/v1","metadata":{"name":"api","namespace":"od-probe","labels":{"lab-namespace":"` + ns + `"},"uid":"` + uid + `","generation":1,"resourceVersion":"9"},"spec":{"replicas":1,"template":{"spec":{"containers":[{"name":"app","readinessProbe":{"httpGet":{"scheme":"HTTP","path":"/healthz","port":8081}}}]}}},"status":{"observedGeneration":1,"updatedReplicas":1}}`
	id := randomID()
	v := LabPlan([]byte(doc), "repair", id)
	if v == nil || v.UID != uid || v.Snapshot != digest(doc) {
		t.Fatal(v)
	}
	for _, s := range []string{strings.Replace(doc, "od-probe", "prod", 1), strings.Replace(doc, uid, "bad", 1), strings.Replace(doc, "8081", "80", 1), strings.Replace(doc, "healthz", "admin", 1)} {
		if LabPlan([]byte(s), "repair", id) != nil {
			t.Fatal("unsafe plan")
		}
	}
	s, e := New("127.0.0.1:8787", false, strings.NewReader("demo operator "+digest(operator)+" alice\ndemo runner "+digest(runner)+" ci\ndemo approver "+digest(other)+" bob"))
	if e != nil {
		t.Fatal(e)
	}
	j, e := s.attach(filepath.Join(t.TempDir(), "journal"), true)
	if e != nil {
		t.Fatal(e)
	}
	defer j.close()
	now := time.Now()
	s.now = func() time.Time { return now }
	send := func(key, op string, status int, args ...string) string {
		b, _ := json.Marshal(args)
		return call(t, s, key, op, string(b), status)
	}
	args := []string{"repair", ns, uid, "9", digest(doc), id}
	for _, mode := range []string{"cancel", "expire", "partial", "success"} {
		var job Task
		if json.Unmarshal([]byte(send(operator, "lab-propose", 200, args...)), &job) != nil {
			t.Fatal("proposal")
		}
		send(operator, "lab-propose", 409, args...)
		a := []string{job.ID, job.Action, job.Input, job.Actor}
		send(operator, "approve", 403, a...)
		send(other, "approve", 409, job.ID, job.Action, digest("changed"), job.Actor)
		send(other, "approve", 200, a...)
		if mode == "cancel" {
			send(other, "cancel", 200, job.ID)
		}
		if mode == "expire" {
			now = now.Add(2 * time.Minute)
		}
		take := []string{job.ID, job.Input, digest(doc)}
		if mode == "cancel" || mode == "expire" {
			send(runner, "lab-take", 409, take...)
			continue
		}
		send(runner, "lab-take", 409, job.ID, job.Input, digest("drift"))
		var ticket struct{ Lease string }
		if json.Unmarshal([]byte(send(runner, "lab-take", 200, take...)), &ticket) != nil {
			t.Fatal("claim")
		}
		send(runner, "lab-take", 409, take...)
		send(runner, "finish", 409, job.ID, ticket.Lease, "clear", "0")
		if mode == "partial" {
			send(runner, "lab-finish", 200, job.ID, ticket.Lease, "uncertain", "")
			continue
		}
		send(runner, "lab-finish", 200, job.ID, ticket.Lease, "verified", digest("after"))
		send(runner, "lab-finish", 409, job.ID, ticket.Lease, "verified", digest("after"))
		send(operator, "lab-propose", 409, "rollback", ns, uid, "10", digest("drift"), id)
		send(operator, "lab-propose", 409, "rollback", ns, ns, "10", digest("after"), id)
		send(operator, "lab-propose", 200, "rollback", ns, uid, "10", digest("after"), id)
	}
}

func TestDispatchSSHIsReadOnly(t *testing.T) {
	id := "aabbccdd-0000-4000-8000-0123456789ab"
	tuple := []string{"inspect", id, id, "1", digest("host"), randomID(), "ssh", "1", digest("plan"), digest("checks")}
	view := func() *LabChange { b, _ := json.Marshal(tuple); return DispatchPlan(b) }
	if v := view(); v == nil || v.Target != "ssh/loopback" || v.Before != 0 || v.After != 0 {
		t.Fatal("SSH inspection")
	}
	for _, op := range []string{"repair", "rollback", "shell"} {
		tuple[0] = op
		if view() != nil {
			t.Fatal("SSH write accepted")
		}
	}
	tuple[0] = "inspect"
	tuple[6] = "helm"
	if view() != nil {
		t.Fatal("SSH adapter substitution")
	}
}
