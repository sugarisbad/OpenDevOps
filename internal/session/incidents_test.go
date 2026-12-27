package session

import (
	"encoding/json"
	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIncidentMemory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OPENDEVOPS_MEMORY_DIR", dir)
	t.Setenv("OPENDEVOPS_MEMORY_KEY", strings.Repeat("ab", 32))
	t.Setenv("OPENDEVOPS_MEMORY_TENANT", "acme")
	t.Setenv("OPENDEVOPS_MEMORY_ENV", "lab")
	m, e := OpenIncidents("demo", "alice")
	if e != nil {
		t.Fatal(e)
	}
	r := analysis.Investigate(t.Context(), "CrashLoopBackOff CANARY", "", analysis.IncidentPolicy{Budget: 5}, nil)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := m.SaveIncident(r); e != nil {
				t.Error(e)
			}
			if _, e := m.History(); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	h, e := m.History()
	if e != nil || len(h.Records) != 8 {
		t.Fatal(e, len(h.Records))
	}
	file := filepath.Join(dir, "incidents-"+m.scope)
	b, _ := os.ReadFile(file)
	if strings.Contains(string(b), "CANARY") {
		t.Fatal("raw input")
	}
	other, _ := OpenIncidents("demo", "bob")
	if x, e := other.History(); e != nil || len(x.Records) != 0 {
		t.Fatal("actor scope")
	}
	if e = os.WriteFile(filepath.Join(dir, "incidents-"+other.scope), b, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = other.History(); e == nil {
		t.Fatal("scope substitution")
	}
	id := h.Records[0].ID
	if _, e = m.Update(id, "resolved"); e != nil {
		t.Fatal(e)
	}
	if _, e = m.Update(id, "unresolved"); e == nil {
		t.Fatal("conflict")
	}
	now := time.Now().Unix()
	h.Version = 1
	h.Records[0].At = now - 86401
	h.Records[1].At = now - 31*86400
	data, _ := json.Marshal(h)
	b, _ = json.Marshal(memoryEnvelope{data, m.mac(data)})
	if e = os.WriteFile(file, b, 0600); e != nil {
		t.Fatal(e)
	}
	h, e = m.History()
	if e != nil || h.Version != 2 || len(h.Records) != 7 || !h.Records[0].Stale {
		t.Fatal(e)
	}
	if _, e = m.Update(id, "resolved"); e == nil {
		t.Fatal("stale")
	}
	if _, e = m.Update(id, "forget"); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 29; i++ {
		h, e = m.SaveIncident(r)
		if e != nil {
			t.Fatal(e)
		}
	}
	if len(h.Records) != 32 {
		t.Fatal("retention")
	}
	r.Journal[0].Result = "CANARY"
	if _, e = m.SaveIncident(r); e == nil {
		t.Fatal("untrusted action")
	}
	if e = os.WriteFile(file, append(b, ' '), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = m.History(); e == nil {
		t.Fatal("tamper")
	}
}
