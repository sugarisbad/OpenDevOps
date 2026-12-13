package change

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"time"
)

const auditName = "changes.jsonl"

var (
	auditPlanID   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	errAuditOpen  = errors.New("cannot securely open change audit log")
	errAuditWrite = errors.New("cannot persist change audit event")
)

// Event contains only the redacted fields permitted in the local audit log.
type Event struct {
	Time   time.Time `json:"time"`
	PlanID string    `json:"plan_id"`
	Stage  string    `json:"stage"`
	Engine string    `json:"engine,omitempty"`
	From   int       `json:"from"`
	To     int       `json:"to"`
}

func (e Event) valid() bool {
	if e.Engine != "" && e.Engine != "terraform" && e.Engine != "ansible" {
		return false
	}
	if e.Time.IsZero() || e.Time.Location() != time.UTC || !auditPlanID.MatchString(e.PlanID) ||
		e.From < 1 || e.From > 100 || e.To < 1 || e.To > 100 {
		return false
	}
	switch e.Stage {
	case "engine_started", "engine_failed":
		return e.Engine != ""
	case "prepared", "declined", "expired", "approved", "stale", "read_failed",
		"write_started", "write_uncertain", "applied", "verified", "verify_failed",
		"rollback_started", "rolled_back", "rollback_uncertain", "rollback_skipped", "cancelled":
		return true
	}
	return false
}

// Audit appends change events to a local file.
type Audit struct {
	file *os.File
}

// OpenAudit opens changes.jsonl under the trusted absolute user config directory.
func OpenAudit(dir string) (*Audit, error) {
	if !filepath.IsAbs(dir) {
		return nil, errAuditOpen
	}
	dir = filepath.Clean(dir)
	if os.MkdirAll(dir, 0700) != nil {
		return nil, errAuditOpen
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, errAuditOpen
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errAuditOpen
	}
	defer root.Close()

	// Avoid opening special files (including blocking FIFOs). Create exclusively
	// or verify the opened handle matches the regular file we inspected.
	flags := os.O_WRONLY | os.O_APPEND
	before, err := root.Lstat(auditName)
	if errors.Is(err, os.ErrNotExist) {
		flags |= os.O_CREATE | os.O_EXCL
	} else if err != nil || !privateAuditFile(before) {
		return nil, errAuditOpen
	}
	f, err := root.OpenFile(auditName, flags, 0600)
	if err != nil {
		return nil, errAuditOpen
	}
	opened, err := f.Stat()
	if err != nil || !privateAuditFile(opened) || (before != nil && !os.SameFile(before, opened)) {
		f.Close()
		return nil, errAuditOpen
	}
	return &Audit{file: f}, nil
}

func privateAuditFile(info os.FileInfo) bool {
	return info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode() == 0600)
}

// Record appends a single bounded JSON line and syncs it before returning success.
func (a *Audit) Record(e Event) error {
	if !e.valid() {
		return errors.New("invalid change audit event")
	}
	return a.appendEvent(struct {
		Event
		Operation string `json:"operation"`
	}{Event: e, Operation: Operation})
}

type FixEvent struct {
	Time   time.Time `json:"time"`
	PlanID string    `json:"plan_id"`
	Stage  string    `json:"stage"`
}

func (a *Audit) RecordFix(e FixEvent) error {
	if e.Time.IsZero() || e.Time.Location() != time.UTC || !auditPlanID.MatchString(e.PlanID) {
		return errors.New("invalid fix audit event")
	}
	switch e.Stage {
	case "prepared", "declined", "approved", "expired", "cancelled", "stale", "read_failed",
		"branch_started", "branch_created", "branch_uncertain", "commit_started", "committed",
		"commit_uncertain", "draft_started", "draft_created", "draft_uncertain":
	default:
		return errors.New("invalid fix audit stage")
	}
	return a.appendEvent(struct {
		FixEvent
		Operation string `json:"operation"`
	}{e, "pin-image"})
}

func (a *Audit) appendEvent(event any) error {
	data, err := json.Marshal(event)
	if err != nil || len(data)+1 > 256 {
		return errAuditWrite
	}
	if _, err := a.file.Write(append(data, '\n')); err != nil {
		return errAuditWrite
	}
	if a.file.Sync() != nil {
		return errAuditWrite
	}
	return nil
}

// Close releases the audit file.
func (a *Audit) Close() error {
	if a.file.Close() != nil {
		return errors.New("cannot close change audit log")
	}
	return nil
}
