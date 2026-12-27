package session

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sugarisbad/OpenDevOps/v3/internal/analysis"
)

// IncidentMemory is local to one OS trust boundary. Keys never enter the envelope.
type IncidentMemory struct {
	dir, scope string
	key        []byte
}
type IncidentRecord struct {
	ID              string                      `json:"id"`
	At              int64                       `json:"at"`
	Observation     string                      `json:"observation"`
	Recommendation  string                      `json:"recommendation,omitempty"`
	Evidence        []analysis.IncidentEvidence `json:"evidence"`
	Actions         []analysis.IncidentEvent    `json:"actions"`
	OperatorOutcome string                      `json:"operator_outcome,omitempty"`
	ConfirmedAt     int64                       `json:"confirmed_at,omitempty"`
	Stale           bool                        `json:"stale"`
}
type IncidentHistory struct {
	Version  int              `json:"version"`
	Advisory bool             `json:"advisory_only"`
	Records  []IncidentRecord `json:"records"`
}
type memoryEnvelope struct {
	Data json.RawMessage
	MAC  []byte
}

var errMemory = errors.New("incident memory unavailable, invalid or conflicting")

func OpenIncidents(project, actor string) (IncidentMemory, error) {
	tenant, env := os.Getenv("OPENDEVOPS_MEMORY_TENANT"), os.Getenv("OPENDEVOPS_MEMORY_ENV")
	dir := os.Getenv("OPENDEVOPS_MEMORY_DIR")
	key, e := hex.DecodeString(os.Getenv("OPENDEVOPS_MEMORY_KEY"))
	fi, stat := os.Lstat(dir)
	if e != nil || len(key) != 32 || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || stat != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return IncidentMemory{}, errMemory
	}
	for _, s := range []string{tenant, project, env, actor} {
		if !environment.MatchString(s) {
			return IncidentMemory{}, errMemory
		}
	}
	hash := sha256.Sum256([]byte(tenant + "\x00" + project + "\x00" + env + "\x00" + actor))
	return IncidentMemory{dir, hex.EncodeToString(hash[:]), key}, nil
}
func (m IncidentMemory) mac(data []byte) []byte {
	h := hmac.New(sha256.New, m.key)
	h.Write([]byte("incident-history/" + m.scope + "/"))
	h.Write(data)
	return h.Sum(nil)
}
func (m IncidentMemory) ReadForImport() (IncidentHistory, error) { return m.transact(nil, true) }
func (m IncidentMemory) History() (IncidentHistory, error)       { return m.transact(nil) }
func (m IncidentMemory) SaveIncident(r analysis.Investigation) (IncidentHistory, error) {
	if r.State != "persistent" && r.State != "clarify" {
		return IncidentHistory{}, errMemory
	}
	return m.transact(func(h *IncidentHistory, now int64) error {
		var id [16]byte
		if _, e := rand.Read(id[:]); e != nil {
			return errMemory
		}
		h.Records = append(h.Records, IncidentRecord{ID: hex.EncodeToString(id[:]), At: now, Observation: r.State, Recommendation: r.Priority, Evidence: r.Evidence, Actions: r.Journal})
		if len(h.Records) > 32 {
			h.Records = h.Records[1:]
		}
		return nil
	})
}
func (m IncidentMemory) Update(id, outcome string) (IncidentHistory, error) {
	return m.transact(func(h *IncidentHistory, now int64) error {
		for i := range h.Records {
			r := &h.Records[i]
			if r.ID != id {
				continue
			}
			if outcome == "forget" {
				h.Records = append(h.Records[:i], h.Records[i+1:]...)
				return nil
			}
			if r.Stale || r.OperatorOutcome != "" || r.Recommendation == "" || (outcome != "resolved" && outcome != "unresolved") {
				return errMemory
			}
			r.OperatorOutcome = outcome
			r.ConfirmedAt = now
			return nil
		}
		return errMemory
	})
}

// Queue same-process contenders before the filesystem lock. A slow fsync
// must not make every goroutine race to create the same directory.
var incidentStripes [256]sync.Mutex

func (m IncidentMemory) transact(change func(*IncidentHistory, int64) error, preview ...bool) (IncidentHistory, error) {
	var bad IncidentHistory
	if len(m.key) != 32 {
		return bad, errMemory
	}
	stripe := &incidentStripes[sha256.Sum256([]byte(m.scope))[0]]
	stripe.Lock()
	defer stripe.Unlock()
	root, e := os.OpenRoot(m.dir)
	if e != nil {
		return bad, errMemory
	}
	defer root.Close()
	name := "incidents-" + m.scope
	lock := name + ".lock"
	deadline := time.Now().Add(5 * time.Second)
	for {
		if e = root.Mkdir(lock, 0700); e == nil {
			break
		}
		if (!os.IsExist(e) && !os.IsPermission(e)) || !time.Now().Before(deadline) {
			return bad, errMemory
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer root.Remove(lock)
	now := time.Now().Unix()
	h := IncidentHistory{2, true, []IncidentRecord{}}
	dirty := change != nil
	if fi, err := root.Lstat(name); err == nil {
		if !fi.Mode().IsRegular() || fi.Size() > projectLimit {
			return bad, errMemory
		}
		f, e := root.Open(name)
		if e != nil {
			return bad, errMemory
		}
		b, e := io.ReadAll(io.LimitReader(f, projectLimit+1))
		f.Close()
		var env memoryEnvelope
		if e != nil || len(b) > projectLimit || !analysis.UniqueJSON(b) || json.Unmarshal(b, &env) != nil || !hmac.Equal(m.mac(env.Data), env.MAC) {
			return bad, errMemory
		}
		canonical, _ := json.Marshal(env)
		if !bytes.Equal(b, canonical) {
			return bad, errMemory
		}
		var saved IncidentHistory
		dec := json.NewDecoder(bytes.NewReader(env.Data))
		dec.DisallowUnknownFields()
		if dec.Decode(&saved) != nil || saved.Version < 1 || saved.Version > 2 || len(saved.Records) > 32 || saved.Records == nil || saved.Version == 2 && !saved.Advisory {
			return bad, errMemory
		}
		if saved.Version == 1 {
			dirty = true
		}
		for _, r := range saved.Records {
			if !validRecord(r) || r.At > now+1 || r.At <= 0 || r.ConfirmedAt > now+1 {
				return bad, errMemory
			}
			if now-r.At >= 30*86400 {
				dirty = true
				continue
			}
			if saved.Version == 1 {
				r.OperatorOutcome = ""
				r.ConfirmedAt = 0
			}
			r.Stale = now-r.At >= 86400
			h.Records = append(h.Records, r)
		}
	} else if len(preview) > 0 || !os.IsNotExist(err) {
		return bad, errMemory
	}
	if change != nil && change(&h, now) != nil {
		return bad, errMemory
	}
	for _, r := range h.Records {
		if !validRecord(r) {
			return bad, errMemory
		}
	}
	if dirty && len(preview) == 0 {
		data, e := json.Marshal(h)
		if e != nil {
			return bad, errMemory
		}
		b, e := json.Marshal(memoryEnvelope{data, m.mac(data)})
		if e != nil || len(b) > projectLimit {
			return bad, errMemory
		}
		tmp := name + ".new"
		f, e := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return bad, errMemory
		}
		defer root.Remove(tmp)
		_, e = f.Write(b)
		if e == nil {
			e = f.Sync()
		}
		if closeErr := f.Close(); e != nil || closeErr != nil || root.Rename(tmp, name) != nil {
			return bad, errMemory
		}
	}
	return h, nil
}

// ValidIncident checks the bounded catalog schema for database imports.
func ValidIncident(r IncidentRecord) bool { return validRecord(r) }
func validRecord(r IncidentRecord) bool {
	id, e := hex.DecodeString(r.ID)
	if e != nil || len(id) != 16 || r.Observation != "clarify" && r.Observation != "persistent" || len(r.Actions) > 5 || len(r.Evidence) > 64 {
		return false
	}
	if (r.OperatorOutcome == "") != (r.ConfirmedAt == 0) || r.OperatorOutcome != "" && (r.OperatorOutcome != "resolved" && r.OperatorOutcome != "unresolved" || r.ConfirmedAt < r.At) {
		return false
	}
	found := r.Recommendation == ""
	for _, v := range r.Evidence {
		if (v.Source != "input" && v.Source != "followup") || v.Line < 1 || v.Line > 1025 || analysis.RuleTitle(v.Rule) == "" {
			return false
		}
		if v.Rule == r.Recommendation && v.Source == "input" {
			found = true
		}
	}
	for _, v := range r.Actions {
		switch v.Tool {
		case "diagnose", "rank", "compare", "catalog":
		default:
			return false
		}
		switch v.Result {
		case "scanned", "no_match", "retry", "fallback", "advisory", "missing", "signal_in_both", "not_confirmed":
		default:
			if analysis.RuleTitle(v.Result) == "" {
				return false
			}
		}
	}
	return found
}
