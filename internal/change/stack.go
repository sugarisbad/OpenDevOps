package change

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

// Only the hash of the explicit inputs, resource identities and recovery
// metadata go into the journal. Never store authorization or kubeconfig here.
type stackState struct {
	Spec       string                  `json:"spec_sha256"`
	Owner      string                  `json:"owner"`
	Image      string                  `json:"image,omitempty"`
	Evidence   string                  `json:"evidence_sha256"`
	Resources  source.ClusterResources `json:"resources"`
	Pending    string                  `json:"pending,omitempty"`
	Destroying bool                    `json:"destroying,omitempty"`
}

var (
	errStackDir  = errors.New("cannot securely open private stack directory")
	errStackData = errors.New("invalid or mismatched stack state; check the original parameters and local journal")
	errStackSave = errors.New("cannot persist stack journal; reconcile the last cloud operation before proceeding")
	stackOwner   = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

func digest(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func stackSpec(s source.ClusterSpec) string {
	return digest(struct {
		Version string
		Spec    source.ClusterSpec
		Steps   []source.ClusterStep
	}{"yandex:v1", s, s.Steps()})
}

type stackStore struct {
	dir  string
	root *os.Root
	lock *os.File
}

func (s *stackStore) close() {
	s.lock.Close() // OS lock is released even on a crash.
	s.root.Close()
}

func openStack(base string, spec source.ClusterSpec) (*stackStore, error) {
	// All profiles addressing the same cloud folder and logical name share
	// one lock, including requests using a different topology or mode.
	return openJournal(base, "stacks", digest([2]string{spec.Folder, spec.Name}))
}

func openJournal(base, category, key string) (*stackStore, error) {
	if !filepath.IsAbs(base) || filepath.Clean(base) != base || base == filepath.Dir(base) {
		return nil, errStackDir
	}
	dir := base
	for _, part := range []string{"", category, key} {
		dir = filepath.Join(dir, part)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, errStackDir
		}
		fi, err := os.Lstat(dir)
		if err != nil || !fi.IsDir() || part != "" && runtime.GOOS != "windows" && fi.Mode().Perm() != 0700 {
			return nil, errStackDir
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errStackDir
	}
	fi, err := root.Lstat("lock")
	if err == nil && !privateAuditFile(fi) || err != nil && !errors.Is(err, os.ErrNotExist) {
		root.Close()
		return nil, errStackDir
	}
	lock, err := root.OpenFile("lock", os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		root.Close()
		return nil, errStackDir
	}
	store := &stackStore{dir, root, lock}
	opened, err := lock.Stat()
	if err != nil || !privateAuditFile(opened) || fi != nil && !os.SameFile(fi, opened) {
		store.close()
		return nil, errStackDir
	}
	if lockStack(lock) != nil {
		store.close()
		return nil, errors.New("cannot lock stack; another operation may be in progress")
	}
	return store, nil
}

const journal = "state.json"

func (s *stackStore) load(spec source.ClusterSpec, destroy bool) (stackState, error) {
	var state stackState
	err := s.read(&state)
	if errors.Is(err, os.ErrNotExist) {
		if destroy {
			return state, errors.New("no local stack journal; refusing to discover deletion targets by name")
		}
		var id [8]byte
		rand.Read(id[:])
		return stackState{Spec: stackSpec(spec), Owner: hex.EncodeToString(id[:]), Resources: source.ClusterResources{}}, nil
	}
	if err != nil ||
		state.Spec != stackSpec(spec) || !stackOwner.MatchString(state.Owner) || !auditPlanID.MatchString(state.Evidence) ||
		state.Resources == nil || state.Destroying && !destroy {
		return state, errStackData
	}
	// A valid checkpoint always represents a prefix, in either direction.
	steps := spec.Steps()
	n := len(state.Resources)
	if n > len(steps) {
		return state, errStackData
	}
	for _, step := range steps[:n] {
		if state.Resources[step.Key].ID == "" {
			return state, errStackData
		}
	}
	if state.Pending != "" {
		i := n
		if state.Destroying {
			i--
		}
		if i < 0 || i >= len(steps) || steps[i].Key != state.Pending {
			return state, errStackData
		}
		if destroy && !state.Destroying {
			return state, errors.New("unresolved creation of " + state.Pending + "; resume provisioning with the original inputs before teardown")
		}
	}
	return state, nil
}

func (s *stackStore) read(state any) error {
	fi, err := s.root.Lstat(journal)
	if errors.Is(err, os.ErrNotExist) {
		return os.ErrNotExist
	}
	if err != nil || !privateAuditFile(fi) || fi.Size() >= 64<<10 {
		return errStackData
	}
	f, err := s.root.Open(journal)
	if err != nil {
		return errStackData
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(fi, info) || !privateAuditFile(info) {
		return errStackData
	}
	data, err := io.ReadAll(io.LimitReader(f, 64<<10))
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err != nil || len(data) >= 64<<10 || dec.Decode(state) != nil || dec.Decode(new(any)) != io.EOF {
		return errStackData
	}
	return nil
}

func (s *stackStore) save(state any) error {
	data, err := json.Marshal(state)
	if err != nil || len(data) >= 64<<10 {
		return errStackSave
	}
	tmp := "journal-" + rand.Text()
	f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errStackSave
	}
	defer s.root.Remove(tmp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil || s.root.Rename(tmp, journal) != nil {
		return errStackSave
	}
	if runtime.GOOS != "windows" {
		dir, err := s.root.Open(".")
		if err != nil {
			return errStackSave
		}
		defer dir.Close()
		if dir.Sync() != nil {
			return errStackSave
		}
	}
	return nil
}
