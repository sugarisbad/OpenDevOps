package session

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
)

const projectLimit = 512 << 10

type ProjectEvent struct {
	Version   int                     `json:"version"`
	ID        string                  `json:"id"`
	Created   time.Time               `json:"created"`
	Expires   time.Time               `json:"expires"`
	Inventory source.ProjectInventory `json:"inventory"`
	Incident  map[string]string       `json:"incident,omitempty"`
}
type ProjectHistory struct {
	Events  []ProjectEvent `json:"events"`
	Invalid []string       `json:"invalid_ids,omitempty"`
}
type ProjectStore struct {
	store Store
	scope string
}

var environment = regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$")

func NewProjectStore(base, root, env string) (ProjectStore, error) {
	abs, e := filepath.Abs(root)
	if e != nil || root == "" || !environment.MatchString(env) {
		return ProjectStore{}, errInvalidFile
	}
	path, e := filepath.EvalSymlinks(abs)
	if e != nil {
		return ProjectStore{}, errInvalidFile
	}
	git, e := os.Lstat(filepath.Join(path, ".git"))
	if e != nil || (!git.IsDir() && !git.Mode().IsRegular()) {
		return ProjectStore{}, errInvalidFile
	}
	scope := fmt.Sprintf("%x", sha256.Sum256([]byte(path+"\x00"+env)))
	return ProjectStore{Store{Dir: filepath.Join(base, "project-"+scope)}, scope}, nil
}

// Validate imported v1 inventories and persisted records before any display.
// This is a closed vocabulary, including map keys, not a best-effort scrubber.
func ProjectSafe(v source.ProjectInventory) bool {
	if v.Schema != 1 || v.Incomplete || v.Signals == nil || v.Environments == nil {
		return false
	}
	for k, n := range v.Signals {
		if n < 1 || n > 10000 || !slices.Contains(strings.Fields("container compose helm kustomize ansible gitlab-ci gitflic-ci jenkins go node python terraform opentofu github-actions gitverse-actions kubernetes"), k) {
			return false
		}
	}
	for k, n := range v.Environments {
		if n < 1 || n > 120000 || !slices.Contains(strings.Fields("prod production staging dev development test qa"), k) {
			return false
		}
	}
	if v.Graph == nil {
		return true
	}
	g := v.Graph
	if len(g.Nodes) > 512 || len(g.Edges) > 2048 || g.Unresolved < 0 || g.Unresolved > 2000000 {
		return false
	}
	ids := map[string]bool{}
	for _, n := range g.Nodes {
		if n.Name != "" || n.Line < 1 || n.Line > 262144 || !ValidID(n.ID) || !ValidID(n.Origin) || ids[n.ID] || !slices.Contains(strings.Fields("compose chart chart-dependency Service Deployment Ingress"), n.Kind) {
			return false
		}
		ids[n.ID] = true
	}
	for _, e := range g.Edges {
		if !ids[e.From] || !ids[e.To] || e.Line < 1 || e.Line > 262144 || !slices.Contains(strings.Fields("depends_on selects routes_to requires"), e.Relation) {
			return false
		}
	}
	return true
}
func validIncident(m map[string]string) bool {
	for k, v := range m {
		if !slices.Contains(strings.Fields("yandex selectel yandex.cluster yandex.groups selectel.cluster selectel.groups kubectl deployment.image pods.container pods.image gitflic.pipeline"), k) ||
			!slices.Contains(strings.Fields("ok not_ready unknown unhealthy empty invalid_response scope_mismatch incomplete missing failed canceled skipped manual running pending created preparing waiting_for_resource scheduled unpinned digest_mismatch image_pull_failed unverified unauthorized forbidden rate_limited timeout not_found unavailable configuration"), v) {
			return false
		}
	}
	return true
}

type projectDisk struct {
	Scope  string       `json:"scope"`
	Event  ProjectEvent `json:"event"`
	Digest string       `json:"digest"`
}

func sealProject(scope string, event ProjectEvent) projectDisk {
	b, _ := json.Marshal(event)
	return projectDisk{scope, event, fmt.Sprintf("%x", sha256.Sum256(b))}
}
func (p ProjectStore) Save(v source.ProjectInventory, incident map[string]string, ttl time.Duration) (ProjectEvent, error) {
	if !ProjectSafe(v) || !validIncident(incident) || ValidateTTL(ttl) != nil {
		return ProjectEvent{}, errInvalidFile
	}
	var id [8]byte
	if _, e := rand.Read(id[:]); e != nil {
		return ProjectEvent{}, errStoreWrite
	}
	now := p.store.now()
	ev := ProjectEvent{2, hex.EncodeToString(id[:]), now, now.Add(ttl), v, incident}
	b, e := json.Marshal(sealProject(p.scope, ev))
	if e != nil || len(b) >= projectLimit {
		return ProjectEvent{}, errInvalidFile
	}
	root, e := p.store.open(true)
	if e != nil {
		return ProjectEvent{}, e
	}
	defer root.Close()
	name := ev.ID + ".json"
	f, e := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if e != nil {
		return ProjectEvent{}, errStoreWrite
	}
	meta, e := f.Stat()
	if e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e != nil || closeErr != nil {
		if meta != nil {
			removeSnapshot(root, name, meta)
		}
		return ProjectEvent{}, errStoreWrite
	}
	return ev, nil
}
func (p ProjectStore) read(root *os.Root, id string, now time.Time) (ProjectEvent, os.FileInfo, error) {
	bad := ProjectEvent{}
	name := id + ".json"
	before, e := root.Lstat(name)
	if e != nil || !privateSnapshot(before) || before.Size() >= projectLimit {
		return bad, nil, errInvalidFile
	}
	f, e := root.Open(name)
	if e != nil {
		return bad, nil, errStoreRead
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !privateSnapshot(info) || !os.SameFile(before, info) {
		return bad, nil, errStoreRead
	}
	b, e := io.ReadAll(io.LimitReader(f, projectLimit))
	var d projectDisk
	if e != nil || len(b) >= projectLimit || json.Unmarshal(b, &d) != nil {
		return bad, nil, errInvalidFile
	}
	ev := d.Event
	expected, _ := json.Marshal(sealProject(p.scope, ev))
	if !bytes.Equal(b, expected) || ev.Version != 2 || ev.ID != id || ev.Created.IsZero() || ev.Created.After(now) || ValidateTTL(ev.Expires.Sub(ev.Created)) != nil || !ProjectSafe(ev.Inventory) || !validIncident(ev.Incident) {
		return bad, nil, errInvalidFile
	}
	return ev, info, nil
}
func (p ProjectStore) History(id string, prune bool) (ProjectHistory, error) {
	h := ProjectHistory{Events: []ProjectEvent{}}
	if id != "" && !ValidID(id) {
		return h, errInvalidFile
	}
	root, e := p.store.open(false)
	if errors.Is(e, os.ErrNotExist) && id == "" {
		return h, nil
	}
	if e != nil {
		return h, e
	}
	defer root.Close()
	now := p.store.now()
	dir, e := root.Open(".")
	if e != nil {
		return h, e
	}
	defer dir.Close()
	files, e := dir.ReadDir(257)
	if e != nil && !errors.Is(e, io.EOF) {
		return h, e
	}
	if len(files) > 256 && id == "" && !prune {
		return h, errStoreRead
	}
	for {
		for _, file := range files {
			key, ok := strings.CutSuffix(file.Name(), ".json")
			if !ok || !ValidID(key) || id != "" && id != key {
				continue
			}
			event, info, err := p.read(root, key, now)
			if err != nil {
				h.Invalid = append(h.Invalid, key)
				continue
			}
			if !now.Before(event.Expires) {
				if prune && removeSnapshot(root, file.Name(), info) != nil {
					return h, errStoreDelete
				}
				continue
			}
			if !prune {
				h.Events = append(h.Events, event)
			}
		}
		if len(files) < 257 {
			break
		}
		files, e = dir.ReadDir(257)
		if e != nil && !errors.Is(e, io.EOF) {
			return h, e
		}
	}
	if id != "" && len(h.Events) == 0 {
		return h, errInvalidFile
	}
	slices.SortFunc(h.Events, func(a, b ProjectEvent) int {
		if a.Created.Equal(b.Created) {
			return strings.Compare(a.ID, b.ID)
		}
		return a.Created.Compare(b.Created)
	})
	slices.Sort(h.Invalid)
	return h, nil
}
func (p ProjectStore) Forget(id string) error {
	if !ValidID(id) {
		return errInvalidFile
	}
	return p.store.Delete(id)
}
