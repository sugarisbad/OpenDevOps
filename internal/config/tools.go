package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Keep machine-specific executable overrides separate from provider settings.
// An empty object records completion of the tool prompt on this machine.
type ToolPaths map[string]string

func toolFile() (string, error) {
	path, err := Path()
	if err != nil || !filepath.IsAbs(path) {
		return "", errors.New("cannot locate an absolute user configuration directory")
	}
	return filepath.Join(filepath.Dir(path), "tools.json"), nil
}

func LoadTools() (ToolPaths, bool, error) {
	path, err := toolFile()
	if err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ToolPaths{}, false, nil
	}
	var paths ToolPaths
	if err != nil || json.Unmarshal(data, &paths) != nil || paths == nil {
		return nil, false, errors.New("cannot read OpenDevOps tools.json; check the file and permissions")
	}
	return paths, true, nil
}

func (paths ToolPaths) Save() error {
	path, err := toolFile()
	if err != nil {
		return err
	}
	return saveJSON(path, paths)
}
