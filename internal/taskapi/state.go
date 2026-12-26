package taskapi

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
)

// matchSnapshot is a conservative local byte comparison, not a backend lock.
// Never return state contents, filesystem paths or the observed digest.
func matchSnapshot(path, expected string) bool {
	if !filepath.IsAbs(path) || !tokenPattern.MatchString(expected) {
		return false
	}
	const limit = 16 << 20
	initial, err := os.Lstat(path)
	if err != nil || !initial.Mode().IsRegular() || initial.Size() < 1 || initial.Size() > limit {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(initial, opened) {
		return false
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, limit+1))
	if err != nil || n != initial.Size() || hex.EncodeToString(h.Sum(nil)) != expected {
		return false
	}
	final, err := os.Lstat(path)
	return err == nil && os.SameFile(initial, final) && initial.ModTime() == final.ModTime() && final.Size() == n
}
