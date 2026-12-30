package install

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alekzonder/oneplan/internal/github"
	"github.com/alekzonder/oneplan/internal/version"
)

const CoreRepo = "alekzonder/oneplan"

// SelfUpdate keeps managed modules from the CLI repository on the selected release.
// An empty version means that neither the CLI nor its modules needed replacement.
func (m *Manager) SelfUpdate(ctx context.Context, repo, wantVersion, exe string) (string, error) {
	releases, err := m.Client.Releases(ctx, repo)
	if err != nil {
		return "", err
	}
	r, err := pick(releases, repo, wantVersion)
	if err != nil {
		return "", err
	}
	target := trimV(r.Tag)
	inst, err := m.Installed()
	if err != nil {
		return "", err
	}
	var names []string
	for name, origin := range inst {
		if origin.Repo != repo {
			continue
		}
		if origin.Version == target {
			data, err := os.ReadFile(filepath.Join(m.Dir, "oneplan-"+name))
			if err == nil && fmt.Sprintf("%x", sha256.Sum256(data)) == origin.SHA256 {
				continue
			}
		}
		names = append(names, name)
	}
	slices.Sort(names)
	candidate := exe
	if target != version.Version {
		candidate, err = m.stageCLI(ctx, r, exe)
		if err != nil {
			return "", err
		}
		defer os.Remove(candidate)
	} else if len(names) == 0 {
		return "", nil
	}

	if len(names) > 0 {
		// The new CLI must validate its own protocol, which may differ from ours.
		dir, err := os.MkdirTemp(m.Dir, ".update-*")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		args := []string{"module", "install", repo, "--modules-dir", dir}
		for _, name := range names {
			args = append(args, name+"@"+target)
		}
		if out, err := exec.CommandContext(ctx, candidate, args...).CombinedOutput(); err != nil {
			return "", fmt.Errorf("cannot stage bundled modules: %w: %s", err, strings.TrimSpace(string(out)))
		}
		if err = m.activate(dir, inst, names, repo, target, candidate, exe); err != nil {
			return "", err
		}
	} else if err = os.Rename(candidate, exe); err != nil {
		return "", fmt.Errorf("cannot replace %s: %w", exe, err)
	}
	return target, nil
}

func (m *Manager) stageCLI(ctx context.Context, r *github.Release, exe string) (string, error) {
	name := "oneplan" + m.suffix()
	asset, ok := findAsset(r, name)
	if !ok {
		return "", fmt.Errorf("release %s has no asset %s", r.Tag, name)
	}
	tmp, _, err := fetch(ctx, m.Client, r, asset, filepath.Dir(exe))
	if err != nil {
		return "", err
	}
	if out, err := exec.CommandContext(ctx, tmp, "--version").CombinedOutput(); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("downloaded oneplan %s does not run: %w: %s", r.Tag, err, out)
	}
	return tmp, nil
}

// Keep the old files until every rename, including the CLI, succeeds.
func (m *Manager) activate(dir string, inst map[string]Installed, names []string, repo, target, candidate, exe string) (err error) {
	staged := Manager{Dir: dir}
	updates, err := staged.Installed()
	if err != nil {
		return err
	}
	var files []string
	for _, name := range names {
		next := updates[name]
		if next.Repo != repo || next.Version != target {
			return fmt.Errorf("missing or mismatched staged module %s", name)
		}
		inst[name] = next
		files = append(files, "oneplan-"+name)
	}
	if err = staged.saveInstalled(inst); err != nil {
		return err
	}
	for _, file := range append(files, ManifestFile) {
		dest := filepath.Join(m.Dir, file)
		backup := filepath.Join(dir, "old-"+file)
		linkErr := os.Link(dest, backup)
		if linkErr != nil && !os.IsNotExist(linkErr) {
			return linkErr
		}
		if err = os.Rename(filepath.Join(dir, file), dest); err != nil {
			return err
		}
		defer func() {
			if err == nil {
				return
			}
			if linkErr == nil {
				err = errors.Join(err, os.Rename(backup, dest))
			} else {
				err = errors.Join(err, os.Remove(dest))
			}
		}()
	}
	if candidate != exe {
		return os.Rename(candidate, exe)
	}
	return nil
}
