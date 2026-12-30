// Package install manages task modules and oneplan itself from GitHub
// Releases: install, update, self-update.
package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/alekzonder/oneplan/internal/github"
	"github.com/alekzonder/oneplan/internal/provider"
	"github.com/alekzonder/oneplan/pkg/module"
)

var errProtocol = errors.New("incompatible module protocol")

var moduleNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Found is a module available in a release.
type Found struct {
	Repo  string
	Tag   string
	Name  string
	Asset github.Asset
}

// Manager installs modules into Dir for the platform OS/Arch.
type Manager struct {
	Client github.Client
	Dir    string
	OS     string
	Arch   string
}

func (m *Manager) suffix() string { return "_" + m.OS + "_" + m.Arch }

// assetName is how a module's release asset is named for this platform.
func (m *Manager) assetName(module string) string {
	return "oneplan-" + module + m.suffix()
}

// modulesIn lists the modules a release offers for this platform, by name.
func (m *Manager) modulesIn(repo string, r *github.Release) []Found {
	var out []Found
	for _, a := range r.Assets {
		name, ok := strings.CutPrefix(a.Name, "oneplan-")
		if !ok {
			continue
		}
		name, ok = strings.CutSuffix(name, m.suffix())
		if !ok || !moduleNameRE.MatchString(name) {
			continue
		}
		out = append(out, Found{Repo: repo, Tag: r.Tag, Name: name, Asset: a})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

// Install installs modules from a repository. Each spec is "name" (latest
// stable release) or "name@version". Without specs it installs every module
// of the latest stable release.
func (m *Manager) Install(ctx context.Context, repo string, specs []string) ([]Found, error) {
	releases, err := m.Client.Releases(ctx, repo)
	if err != nil {
		return nil, err
	}
	var todo []Found
	if len(specs) == 0 {
		r, err := pick(releases, repo, "")
		if err != nil {
			return nil, err
		}
		todo = m.modulesIn(repo, r)
		if len(todo) == 0 {
			return nil, fmt.Errorf("release %s of %s has no modules for %s/%s (expected assets named %s)",
				r.Tag, repo, m.OS, m.Arch, m.assetName("<name>"))
		}
	}
	for _, spec := range specs {
		name, version, _ := strings.Cut(spec, "@")
		if !moduleNameRE.MatchString(name) {
			return nil, fmt.Errorf("invalid module name %q", name)
		}
		r, err := pick(releases, repo, version)
		if err != nil {
			return nil, err
		}
		asset, ok := findAsset(r, m.assetName(name))
		if !ok {
			return nil, fmt.Errorf("release %s of %s has no module %q for %s/%s (no asset %s)",
				r.Tag, repo, name, m.OS, m.Arch, m.assetName(name))
		}
		todo = append(todo, Found{Repo: repo, Tag: r.Tag, Name: name, Asset: asset})
	}
	for _, f := range todo {
		r, _ := pick(releases, repo, f.Tag)
		if err := m.installOne(ctx, r, f); err != nil {
			return nil, fmt.Errorf("module %s %s: %w", f.Name, f.Tag, err)
		}
	}
	return todo, nil
}

// installOne downloads, verifies and activates one module. Until the final
// rename the previously installed module stays in place.
func (m *Manager) installOne(ctx context.Context, r *github.Release, f Found) error {
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	tmp, sum, err := fetch(ctx, m.Client, r, f.Asset, m.Dir)
	if err != nil {
		return err
	}
	defer os.Remove(tmp) // a no-op after the rename
	info, err := provider.Describe(ctx, tmp)
	if info.Protocol != 0 && info.Protocol != module.ProtocolVersion {
		return fmt.Errorf("%w: %d", errProtocol, info.Protocol)
	}
	if err != nil {
		return fmt.Errorf("downloaded file is not a working module: %w", err)
	}
	if info.Name != f.Name {
		return fmt.Errorf("asset %s contains module %q, expected %q", f.Asset.Name, info.Name, f.Name)
	}
	inst, err := m.Installed()
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(m.Dir, "oneplan-"+f.Name)); err != nil {
		return err
	}
	inst[f.Name] = Installed{Repo: f.Repo, Version: trimV(f.Tag), SHA256: sum}
	return m.saveInstalled(inst)
}

// Update brings the named modules (all recorded ones without names) to the
// latest stable release of the repository they were installed from. Modules
// that cannot or need not be updated are explained in skipped.
func (m *Manager) Update(ctx context.Context, names []string) (updated []Found, skipped []string, err error) {
	inst, err := m.Installed()
	if err != nil {
		return nil, nil, err
	}
	if len(names) == 0 {
		for name := range inst {
			names = append(names, name)
		}
		sort.Strings(names)
	}
	cache := map[string][]github.Release{}
	for _, name := range names {
		origin, ok := inst[name]
		if !ok {
			skipped = append(skipped, fmt.Sprintf("%s: not installed with \"oneplan module install\", its source is unknown", name))
			continue
		}
		releases, ok := cache[origin.Repo]
		if !ok {
			if releases, err = m.Client.Releases(ctx, origin.Repo); err != nil {
				return updated, skipped, err
			}
			cache[origin.Repo] = releases
		}
		f, reason, err := m.updateOne(ctx, releases, name, origin)
		if err != nil {
			return updated, skipped, fmt.Errorf("module %s: %w", name, err)
		}
		if reason != "" {
			skipped = append(skipped, name+": "+reason)
			continue
		}
		updated = append(updated, f)
	}
	return updated, skipped, nil
}

// updateOne updates one module. A reason means there was nothing to do or
// the new release cannot be used with this oneplan; an error means the
// update was attempted and failed (download, checksum, broken module).
func (m *Manager) updateOne(ctx context.Context, releases []github.Release, name string, origin Installed) (Found, string, error) {
	r, err := pick(releases, origin.Repo, "")
	if err != nil {
		return Found{}, err.Error(), nil
	}
	if trimV(r.Tag) == origin.Version {
		return Found{}, "up to date (" + origin.Version + ")", nil
	}
	asset, ok := findAsset(r, m.assetName(name))
	if !ok {
		return Found{}, fmt.Sprintf("release %s of %s no longer has this module", r.Tag, origin.Repo), nil
	}
	f := Found{Repo: origin.Repo, Tag: r.Tag, Name: name, Asset: asset}
	err = m.installOne(ctx, r, f)
	if errors.Is(err, errProtocol) {
		return Found{}, fmt.Sprintf("release %s not installed: %v", r.Tag, err), nil
	}
	if err != nil {
		return Found{}, "", fmt.Errorf("release %s: %w", r.Tag, err)
	}
	return f, "", nil
}
