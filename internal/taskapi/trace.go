package taskapi

import (
	"github.com/sugarisbad/OpenDevOps/v2/internal/source"
	"os"
	"path/filepath"
)

func ReleaseTrace(root, name string) source.Trace {
	invalid := func() source.Trace { return source.TraceRelease("", nil, nil, nil) }
	if !filepath.IsAbs(root) || !projectName.MatchString(name) {
		return invalid()
	}
	dir := filepath.Join(root, name)
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return invalid()
	}
	for _, file := range []string{"expected.json", "trusted.pem", "signed.json"} {
		st, e := os.Lstat(filepath.Join(dir, file))
		if e == nil && !st.Mode().IsRegular() {
			return invalid()
		}
	}
	return source.TraceRelease(dir, boundedFile(dir, "regional.json"), boundedFile(dir, "export.json"), boundedFile(dir, "inventory.json"))
}
