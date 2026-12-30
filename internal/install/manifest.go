package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ManifestFile records where each installed module came from.
const ManifestFile = "installed.json"

// Installed is the origin of one installed module.
type Installed struct {
	Repo    string `json:"repo"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// Installed returns the manifest: module name → origin. Modules copied into
// the directory by hand are not in it.
func (m *Manager) Installed() (map[string]Installed, error) {
	out := map[string]Installed{}
	data, err := os.ReadFile(filepath.Join(m.Dir, ManifestFile))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("%s is corrupt: %w", filepath.Join(m.Dir, ManifestFile), err)
	}
	if out == nil {
		return nil, errors.New("invalid installed.json")
	}
	for name := range out {
		if !moduleNameRE.MatchString(name) {
			return nil, fmt.Errorf("invalid module name %q", name)
		}
	}
	return out, nil
}

func (m *Manager) saveInstalled(inst map[string]Installed) error {
	data, err := json.MarshalIndent(inst, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(m.Dir, ".manifest-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(m.Dir, ManifestFile))
}
