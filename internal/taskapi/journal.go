package taskapi

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

const journalLimit = 8 << 20
const magic = "OpenDevOps audit v1\n"

type entry struct {
	Project string
	Event   Event
}
type journal struct {
	file     *os.File
	lock     string
	size     int
	previous string
	failed   bool
}

func (j *journal) close() {
	if j.file != nil {
		j.file.Close()
	}
	os.Remove(j.lock)
}
func (j *journal) append(name string, e Event) {
	if j.failed {
		return
	}
	data, _ := json.Marshal(entry{name, e})
	sum := digest(j.previous + string(data))
	line := sum + " " + string(data) + "\n"
	if j.size+len(line) > journalLimit {
		j.failed = true
		return
	}
	if _, err := j.file.WriteString(line); err != nil || j.file.Sync() != nil {
		j.failed = true
		return
	}
	j.previous = sum
	j.size += len(line)
}

// Attach before serving. All subsequent writes run under the server mutex.
func (s *Server) attach(path string, create bool) (*journal, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, invalid
	}
	j := &journal{lock: path + ".lock", previous: magic}
	lock, err := os.OpenFile(j.lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, invalid
	}
	lock.Close()
	ok := false
	defer func() {
		if !ok {
			j.close()
		}
	}()
	flags := os.O_RDWR | os.O_APPEND
	if create {
		flags |= os.O_CREATE | os.O_EXCL
	} else {
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() {
			return nil, invalid
		}
	}
	j.file, err = os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, invalid
	}
	if create {
		if _, err = j.file.WriteString(magic); err != nil || j.file.Sync() != nil {
			return nil, invalid
		}
	}
	if _, err = j.file.Seek(0, io.SeekStart); err != nil {
		return nil, invalid
	}
	b, err := io.ReadAll(io.LimitReader(j.file, journalLimit+1))
	if err != nil || len(b) > journalLimit || !bytes.HasPrefix(b, []byte(magic)) || b[len(b)-1] != '\n' {
		return nil, invalid
	}
	j.size = len(b)
	for line := range bytes.Lines(b[len(magic):]) {
		if len(line) < 67 || len(line) > 1024 || line[64] != ' ' {
			return nil, invalid
		}
		data := line[65 : len(line)-1]
		sum := digest(j.previous + string(data))
		var v entry
		if sum != string(line[:64]) || json.Unmarshal(data, &v) != nil || s.projects[v.Project] == nil {
			return nil, invalid
		}
		j.previous = sum
		p := s.projects[v.Project]
		if v.Event.State == "runner_revoked" {
			p.revoked = true
		}
		if v.Event.Input != "" && !p.review {
			return nil, invalid
		}
		p.remember(v.Event)
	}
	for name, p := range s.projects {
		p.name = name
		p.j = j
	}
	ok = true
	return j, nil
}
