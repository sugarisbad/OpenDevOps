package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

func TestProjectRetention(t *testing.T) {
	root := t.TempDir()
	if e := os.Mkdir(filepath.Join(root, ".git"), 0700); e != nil {
		t.Fatal(e)
	}
	p, e := NewProjectStore(t.TempDir(), root, "staging")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	p.store.Now = func() time.Time { return now }
	v := source.ProjectInventory{Schema: 1, Signals: map[string]int{"compose": 1}, Environments: map[string]int{}}
	if _, e = p.Save(v, map[string]string{"gitflic.pipeline": "secret"}, time.Hour); e == nil {
		t.Fatal("untrusted incident accepted")
	}
	if _, e = p.Save(v, nil, time.Minute); e == nil {
		t.Fatal("short TTL")
	}
	first, e := p.Save(v, nil, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	damaged, e := p.Save(v, nil, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	bad := filepath.Join(p.store.Dir, damaged.ID+".json")
	if e = os.WriteFile(bad, []byte("DO_NOT_EXPORT"), 0600); e != nil {
		t.Fatal(e)
	}
	later, e := p.Save(v, nil, 24*time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	h, e := p.History("", false)
	if e != nil || len(h.Events) != 2 || len(h.Invalid) != 1 || h.Invalid[0] != damaged.ID {
		t.Fatal(h, e)
	}
	now = now.Add(2 * time.Hour)
	if _, e = p.History(first.ID, false); e == nil {
		t.Fatal("loaded expired")
	}
	if _, e = p.History("", true); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(p.store.Dir, first.ID+".json")); !os.IsNotExist(e) {
		t.Fatal("expired record remains")
	}
	if _, e = os.Stat(bad); e != nil {
		t.Fatal("removed corrupt record")
	}
	if e = p.Forget(damaged.ID); e != nil {
		t.Fatal(e)
	}
	h, e = p.History("", false)
	if e != nil || len(h.Events) != 1 || h.Events[0].ID != later.ID || len(h.Invalid) != 0 {
		t.Fatal("history lost")
	}
}
