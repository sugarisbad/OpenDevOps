package session

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const snapshotLimit = 64 << 10

var (
	errStoreOpen   = errors.New("cannot securely open session directory")
	errStoreRead   = errors.New("cannot read session snapshot")
	errStoreWrite  = errors.New("cannot save session snapshot")
	errStoreDelete = errors.New("cannot delete session snapshot")
	errInvalidFile = errors.New("invalid or unsupported session snapshot")
)

// Store keeps immutable snapshots in a dedicated absolute directory.
type Store struct {
	Dir string
	Now func() time.Time
}

func (s Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s Store) open(create bool) (*os.Root, error) {
	dir := filepath.Clean(s.Dir)
	parts := strings.Split(filepath.ToSlash(s.Dir), "/")
	if !filepath.IsAbs(dir) || dir == filepath.Dir(dir) || slices.Contains(parts, "..") {
		return nil, errStoreOpen
	}
	// The OS configuration base can contain system links (e.g. /var on
	// macOS). Reject links at the application and sessions directories.
	parent, err := os.Lstat(filepath.Dir(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) || err == nil && !parent.IsDir() {
		return nil, errStoreOpen
	}
	if create && os.MkdirAll(dir, 0700) != nil {
		return nil, errStoreOpen
	}
	info, err := os.Lstat(dir)
	if !create && errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil || !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0700) {
		return nil, errStoreOpen
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errStoreOpen
	}
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		root.Close()
		return nil, errStoreOpen
	}
	return root, nil
}

// Save writes a new snapshot without replacing any existing file.
func (s Store) Save(history []Entry, ttl time.Duration) (Snapshot, error) {
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Snapshot{}, errStoreWrite
	}
	now := s.now()
	snap := Snapshot{
		Version: Version, ID: hex.EncodeToString(id[:]),
		Created: now, Expires: now.Add(ttl), History: history,
	}
	if snap.Validate() != nil {
		return Snapshot{}, errInvalidFile
	}
	data, err := json.Marshal(snap)
	if err != nil || len(data) >= snapshotLimit {
		return Snapshot{}, errInvalidFile
	}
	root, err := s.open(true)
	if err != nil {
		return Snapshot{}, err
	}
	defer root.Close()
	name := snap.ID + ".json"
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return Snapshot{}, errStoreWrite
	}
	info, err := f.Stat()
	if err != nil || !privateSnapshot(info) {
		f.Close()
		if info != nil {
			removeSnapshot(root, name, info)
		}
		return Snapshot{}, errStoreWrite
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		removeSnapshot(root, name, info)
		return Snapshot{}, errStoreWrite
	}
	snap.History = slices.Clone(history)
	for i := range snap.History {
		snap.History[i].Checks = slices.Clone(history[i].Checks)
		snap.History[i].Counts = maps.Clone(history[i].Counts)
	}
	return snap, nil
}

func privateSnapshot(info os.FileInfo) bool {
	return info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode() == 0600)
}

// readSnapshot validates content and identity, leaving expired files available to Prune.
func readSnapshot(root *os.Root, id string, now time.Time) (Snapshot, os.FileInfo, error) {
	name := id + ".json"
	before, err := root.Lstat(name)
	if err != nil {
		return Snapshot{}, nil, errStoreRead
	}
	if !privateSnapshot(before) || before.Size() >= snapshotLimit {
		return Snapshot{}, nil, errInvalidFile
	}
	f, err := root.Open(name)
	if err != nil {
		return Snapshot{}, nil, errStoreRead
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) || !privateSnapshot(opened) {
		return Snapshot{}, nil, errStoreRead
	}
	data, err := io.ReadAll(io.LimitReader(f, snapshotLimit))
	if err != nil {
		return Snapshot{}, nil, errStoreRead
	}
	var snap Snapshot
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if len(data) >= snapshotLimit || dec.Decode(&snap) != nil || dec.Decode(new(any)) != io.EOF ||
		snap.ID != id || snap.Version != Version || snap.Created.After(now) || snap.Validate() != nil {
		return Snapshot{}, nil, errInvalidFile
	}
	return snap, opened, nil
}

// Match the exact directory entry even on case-insensitive filesystems.
func (s Store) openNamed(id string) (*os.Root, error) {
	if !ValidID(id) {
		return nil, errInvalidFile
	}
	root, err := s.open(false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errStoreRead
	}
	if err != nil {
		return nil, err
	}
	files, err := fs.ReadDir(root.FS(), ".")
	if err == nil {
		for _, file := range files {
			if file.Name() == id+".json" {
				return root, nil
			}
		}
	}
	root.Close()
	return nil, errStoreRead
}

// Load returns a snapshot only while its lifetime is still active.
func (s Store) Load(id string) (Snapshot, error) {
	root, err := s.openNamed(id)
	if err != nil {
		return Snapshot{}, err
	}
	defer root.Close()
	now := s.now()
	snap, _, err := readSnapshot(root, id, now)
	if err != nil {
		return Snapshot{}, err
	}
	if !now.Before(snap.Expires) {
		return Snapshot{}, errors.New("session snapshot has expired")
	}
	return snap, nil
}

func (s Store) walk(wantExpired bool, visit func(*os.Root, Snapshot, os.FileInfo) error) error {
	root, err := s.open(false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	files, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return errStoreRead
	}
	now := s.now()
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok || !ValidID(id) {
			continue
		}
		snap, info, err := readSnapshot(root, id, now)
		if err == errInvalidFile {
			continue
		}
		if err != nil {
			return err
		}
		expired := !now.Before(snap.Expires)
		if expired != wantExpired {
			continue
		}
		if err := visit(root, snap, info); err != nil {
			return err
		}
	}
	return nil
}

// List returns active snapshots newest first, breaking ties by ID.
func (s Store) List() ([]Snapshot, error) {
	snaps := []Snapshot{}
	err := s.walk(false, func(_ *os.Root, snap Snapshot, _ os.FileInfo) error {
		snaps = append(snaps, snap)
		return nil
	})
	if err != nil {
		return nil, err
	}
	// ReadDir already orders filenames by ID.
	slices.SortStableFunc(snaps, func(a, b Snapshot) int { return b.Created.Compare(a.Created) })
	return snaps, nil
}

func removeSnapshot(root *os.Root, name string, expected os.FileInfo) error {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || (expected != nil && !os.SameFile(info, expected)) {
		return errStoreDelete
	}
	if root.Remove(name) != nil {
		return errStoreDelete
	}
	return nil
}

// Delete removes a named regular file even if its contents cannot be loaded.
func (s Store) Delete(id string) error {
	root, err := s.openNamed(id)
	if err != nil {
		return err
	}
	defer root.Close()
	return removeSnapshot(root, id+".json", nil)
}

// Prune removes only validated, expired snapshots.
func (s Store) Prune() (int, error) {
	count := 0
	err := s.walk(true, func(root *os.Root, snap Snapshot, info os.FileInfo) error {
		if err := removeSnapshot(root, snap.ID+".json", info); err != nil {
			return err
		}
		count++
		return nil
	})
	return count, err
}
