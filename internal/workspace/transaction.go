package workspace

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const staging = stateDir + "/layout"
const journal = staging + "/moves.json"
const installing = staging + "/installing"

type move struct {
	From, To string
	Notes    bool
	Digest   [sha256.Size]byte
	doc      *Document
	data     []byte
}

func containerFile(path string) bool {
	return strings.HasPrefix(filepath.Base(path), "0000-") && strings.HasSuffix(path, ".md")
}
func taskPath(path string, notes bool) bool {
	tree, rest, ok := strings.Cut(path, "/")
	return ok && slices.Contains(trees, tree) && fs.ValidPath(path) && !strings.Contains("/"+rest, "/docs/") &&
		(notes && filepath.Base(path) == "docs" || !notes && strings.HasSuffix(path, ".md"))
}

func (w *Workspace) validateLayout(paths map[string]string) error {
	_, err := w.layoutMoves(paths)
	return err
}
func (w *Workspace) layoutMoves(paths map[string]string) ([]move, error) {
	var moves []move
	targets := map[string]bool{}
	ids := map[string]bool{}
	for k, d := range w.Docs {
		id := text(d.Task["id"])
		key := text(d.Task["key"])
		if !shortID.MatchString(id) || ids[id] || key != "" && w.Docs[id] != nil || cmp.Or(key, id) != k {
			return nil, fmt.Errorf("invalid or duplicate task identity %q (%s)", id, k)
		}
		ids[id] = true
		to := paths[k]
		if !taskPath(to, false) || targets[to] {
			return nil, fmt.Errorf("invalid or duplicate task path %q", to)
		}
		targets[to] = true
		from := ""
		if d.original != nil {
			from = d.Path
			if !taskPath(from, false) {
				return nil, fmt.Errorf("invalid document path %q", from)
			}
			if err := w.verify(from, d.original); err != nil {
				return nil, err
			}
		}
		data := d.original
		if w.dirty(d) {
			b, err := render(d)
			if err != nil {
				return nil, err
			}
			data = b
		}
		if from != to || !bytes.Equal(data, d.original) {
			moves = append(moves, move{From: from, To: to, doc: d, data: data, Digest: sha256.Sum256(data)})
		}
		if containerFile(from) && filepath.Dir(from) != filepath.Dir(to) {
			src := filepath.Join(filepath.Dir(from), "docs")
			info, err := w.root.Lstat(src)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !info.IsDir() || !containerFile(to) {
				return nil, fmt.Errorf("cannot move %s", src)
			}
			moves = append(moves, move{From: src, To: filepath.Join(filepath.Dir(to), "docs"), Notes: true})
		}
	}
	return moves, w.checkMoves(moves)
}

func (w *Workspace) checkMoves(moves []move) error {
	sources, targets := map[string]bool{}, map[string]bool{}
	for _, m := range moves {
		if (m.From != "" && sources[m.From]) || targets[m.To] {
			return fmt.Errorf("layout collision: %s", m.To)
		}
		sources[m.From] = true
		targets[m.To] = true
	}
	for _, m := range moves {
		for p := m.To; p != "."; p = filepath.Dir(p) {
			info, err := w.root.Lstat(p)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			if p == m.To && !sources[p] || p != m.To && !info.IsDir() {
				return fmt.Errorf("layout collision: %s", p)
			}
		}
	}
	return nil
}

func (w *Workspace) verify(path string, expected []byte) error {
	info, err := w.root.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("expected file: %s", path)
	}
	b, err := w.root.ReadFile(path)
	if err != nil || !bytes.Equal(b, expected) {
		return fmt.Errorf("%s changed on disk", path)
	}
	return nil
}

func oldPath(i int) string { return fmt.Sprintf("%s/old-%d", staging, i) }
func newPath(i int) string { return fmt.Sprintf("%s/new-%d", staging, i) }

// Stage every original before installing any destination, including swaps of docs/.
func (w *Workspace) applyLayout(paths map[string]string) error {
	moves, err := w.layoutMoves(paths)
	if err != nil || len(moves) == 0 {
		return err
	}
	if err = w.root.Mkdir(staging, 0700); err != nil {
		return err
	}
	data, err := json.Marshal(moves)
	if err != nil {
		return err
	}
	if err = w.write(journal, data, true); err != nil {
		return err
	}
	if err = w.install(moves); err != nil {
		return errors.Join(err, w.recoverLayout())
	}
	if err = w.finishLayout(); err != nil {
		return err
	}
	for _, m := range moves {
		if !m.Notes {
			m.doc.Path = m.To
			m.doc.original = m.data
		}
		for p := filepath.Dir(m.From); strings.Contains(p, "/"); p = filepath.Dir(p) {
			if w.root.Remove(p) != nil {
				break
			}
		}
	}
	return nil
}

func (w *Workspace) install(moves []move) error {
	for i, m := range moves {
		if !m.Notes {
			if err := w.write(newPath(i), m.data, true); err != nil {
				return err
			}
		}
		if m.From != "" {
			if err := w.root.Rename(m.From, oldPath(i)); err != nil {
				return err
			}

		}
	}
	for i, m := range moves {
		if !m.Notes && m.From != "" {
			if err := w.verify(oldPath(i), m.doc.original); err != nil {
				return err
			}
		}
	}
	if err := w.write(installing, nil, true); err != nil {
		return err
	}
	for i, m := range moves {
		if err := ensureDir(w.root, filepath.Dir(m.To)); err != nil {
			return err
		}
		if m.Notes {
			if err := w.moveAside(oldPath(i), m.To); err != nil {
				return err
			}
		} else if err := w.root.Link(newPath(i), m.To); err != nil {
			return err
		}
	}
	return nil
}
func (w *Workspace) moveAside(src, dst string) error {
	if _, err := w.root.Lstat(dst); !os.IsNotExist(err) {
		return fmt.Errorf("refusing to overwrite %s", dst)
	}
	return w.root.Rename(src, dst)
}

// The marker stays until every installed destination has been moved out of the way.
// A second interruption during rollback can therefore resume either phase.
func (w *Workspace) recoverLayout() error {
	i, err := w.root.Lstat(staging)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !i.IsDir() {
		return fmt.Errorf("unexpected file: %s", staging)
	}
	b, err := w.root.ReadFile(journal)
	if os.IsNotExist(err) {
		return w.root.Remove(staging)
	}
	if err != nil {
		return err
	}
	var moves []move
	if err = json.Unmarshal(b, &moves); err != nil {
		return err
	}
	for _, m := range moves {
		if !taskPath(m.To, m.Notes) || (m.From != "" || m.Notes) && !taskPath(m.From, m.Notes) {
			return errors.New("invalid layout journal")
		}
	}
	if _, err = w.root.Lstat(installing); err == nil {
		for i, m := range moves {
			if err = w.undoInstall(i, m); err != nil {
				return err
			}
		}
		if err = w.root.Remove(installing); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for i, m := range moves {
		if _, err = w.root.Lstat(oldPath(i)); os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err = w.moveAside(oldPath(i), m.From); err != nil {
			return err
		}
	}
	return w.finishLayout()
}

func (w *Workspace) undoInstall(i int, m move) error {
	if m.Notes {
		_, err := w.root.Lstat(oldPath(i))
		if os.IsNotExist(err) {
			return w.moveAside(m.To, oldPath(i))
		}
		return err
	}
	dst, err := w.root.Lstat(m.To)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	src, err := w.root.Lstat(newPath(i))
	if err != nil {
		return err
	}
	if os.SameFile(src, dst) {
		b, err := w.root.ReadFile(m.To)
		if err != nil || sha256.Sum256(b) != m.Digest {
			return fmt.Errorf("changed during recovery: %s; originals retained in %s", m.To, staging)
		}
		return w.root.Remove(m.To)
	}
	return nil
}
func (w *Workspace) finishLayout() error {
	done := staging + "-" + rand.Text()
	if err := w.root.Rename(staging, done); err != nil {
		return err
	}
	return w.root.RemoveAll(done)
}
