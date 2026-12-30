// Package workspace manages the local task files and their synchronization base.
package workspace

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/alekzonder/oneplan/pkg/module"
	"gopkg.in/yaml.v3"
)

type Task = module.Task
type Record = module.Record

var text = module.Text
var list = module.Strings

type Document struct {
	Path     string
	Task     Task
	original []byte
}
type Entry struct {
	Path      string
	Base      Task
	Local     Task
	Warning   string
	Conflicts map[string]any
}
type State struct {
	Entries map[string]*Entry
	Pending map[string]string
	Fields  map[string]string
}
type Snapshot struct {
	Time    string
	Records map[string]Record
	Missing map[string]string
}
type Workspace struct {
	root    *os.Root
	lock    *os.File
	Docs    map[string]*Document
	ids     map[string]*Document
	created string
	State
	Snapshot
	Log      []string
	Problems []string
}

const config = `module: yandex-tracker
params:
  token: ${TRACKER_TOKEN}
  organization: ${TRACKER_ORG_ID}
  queries:
    - 'Assignee: me() Resolution: empty()'
`

func find() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		p := filepath.Join(dir, ".oneplan")
		i, err := os.Lstat(p)
		if err == nil {
			if !i.IsDir() {
				return "", fmt.Errorf("%s is not a directory", p)
			}
			return p, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(dir) == dir {
			return "", fs.ErrNotExist
		}
		dir = filepath.Dir(dir)
	}
}
func Init() error {
	p, err := find()
	if errors.Is(err, fs.ErrNotExist) {
		p = ".oneplan"
		err = os.Mkdir(p, 0700)
	}
	if err != nil {
		return err
	}
	r, err := os.OpenRoot(p)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	for _, dir := range []string{"tasks", "ideas", "projects", ".state", ".cache"} {
		if err = r.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	for path, data := range map[string]string{"config.yaml": config, ".gitignore": ".state/\n.cache/\n"} {
		f, err := r.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(data)
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
	}
	return nil
}
func Open() (*Workspace, error) {
	p, err := find()
	if err != nil {
		return nil, fmt.Errorf("run oneplan init: %w", err)
	}
	r, err := os.OpenRoot(p)
	if err != nil {
		return nil, err
	}
	w := &Workspace{root: r, Docs: map[string]*Document{}, State: State{Entries: map[string]*Entry{}, Pending: map[string]string{}}, Snapshot: Snapshot{Records: map[string]Record{}}}
	if err = w.load(); err != nil {
		w.Close()
		return nil, err
	}
	return w, nil
}
func (w *Workspace) load() error {
	if err := w.root.MkdirAll(".state", 0700); err != nil {
		return err
	}
	f, err := w.root.OpenFile(".state/lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	w.lock = f
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("workspace busy: %w", err)
	}
	for path, v := range map[string]any{".state/base.json": &w.State, ".cache/snapshot.json": &w.Snapshot} {
		b, err := w.root.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err = json.Unmarshal(b, v); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	for k, e := range w.Entries {
		if e == nil || e.Base == nil {
			return fmt.Errorf("invalid stored base for %s", k)
		}
	}
	if w.Entries == nil || w.Pending == nil {
		return errors.New("invalid workspace state")
	}
	return w.scan()
}
func (w *Workspace) Close() {
	if w.lock != nil {
		_ = w.lock.Close()
	}
	_ = w.root.Close()
}
func (w *Workspace) scan() error {
	err := fs.WalkDir(w.root.FS(), "tasks", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("expected regular file: %s", path)
		}
		raw, err := w.root.ReadFile(path)
		if err != nil {
			return err
		}
		t, err := parse(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for _, ref := range append(list(t["depends_on"]), text(t["parent"])) {
			if !validReference(path, ref) {
				return fmt.Errorf("%s: reference outside tasks: %s", path, ref)
			}
		}
		k := text(t["key"])
		if k == "" {
			k = path
		}
		if old := w.Docs[k]; old != nil {
			return fmt.Errorf("duplicate %s in %s and %s", k, path, old.Path)
		}
		w.Docs[k] = &Document{path, t, raw}
		return nil
	})
	if err != nil {
		return err
	}
	for _, d := range w.Docs {
		if d.Task["oneplan_id"] != nil {
			if err = w.assignID(d); err != nil {
				return err
			}
		}
	}
	for _, k := range keys(w.Docs) {
		d := w.Docs[k]
		if d.Task["oneplan_id"] == nil {
			if err = w.assignID(d); err != nil {
				return err
			}
		}
	}
	return nil
}
func validReference(path, ref string) bool {
	if !strings.HasSuffix(ref, ".md") {
		return true
	}
	return !filepath.IsAbs(ref) && strings.HasPrefix(filepath.Join(filepath.Dir(path), ref), "tasks/")
}
func parse(raw []byte) (Task, error) {
	s := strings.ReplaceAll(string(raw), "\r\n", "\n")
	header, body, ok := strings.Cut(strings.TrimPrefix(s, "---\n"), "\n---\n")
	if !ok || !strings.HasPrefix(s, "---\n") {
		return nil, errors.New("expected YAML front matter")
	}
	var t Task
	if err := yaml.Unmarshal([]byte(header), &t); err != nil || t == nil {
		return nil, errors.New("invalid task YAML")
	}
	if t["key"] == nil && t["tracker"] != nil {
		t["key"] = filepath.Base(strings.TrimRight(text(t["tracker"]), "/"))
	}
	if t["planning_status"] == nil && t["planner_status"] != nil {
		t["planning_status"] = strings.ToLower(text(t["planner_status"]))
	}
	if t["status"] == nil && t["tracker_status"] != nil {
		t["status"] = t["tracker_status"]
	}
	if t["title"] == nil && strings.HasPrefix(body, "# ") {
		title, _, _ := strings.Cut(body, "\n")
		t["title"] = title[2:]
	}
	if val, ok := t["depends_on"]; ok {
		if _, ok := val.([]any); !ok {
			return nil, errors.New("depends_on must be a list")
		}
		for _, x := range val.([]any) {
			if s, ok := x.(string); !ok || s == "" {
				return nil, errors.New("invalid dependency")
			}
		}
	}
	t["description"] = body
	return t, nil
}
func (w *Workspace) write(path string, b []byte, expected []byte, check bool) error {
	tmp := filepath.Join(filepath.Dir(path), ".tmp-"+rand.Text())
	f, err := w.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = w.root.Remove(tmp) }()
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if check {
		if expected == nil {
			return w.root.Link(tmp, path)
		}
		old, err := w.root.ReadFile(path)
		if err != nil || !bytes.Equal(old, expected) {
			return fmt.Errorf("%s changed on disk", path)
		}
	}
	return w.root.Rename(tmp, path)
}
func (w *Workspace) save(d *Document) error {
	for _, ref := range append(list(d.Task["depends_on"]), text(d.Task["parent"])) {
		if !validReference(d.Path, ref) {
			return fmt.Errorf("reference outside tasks: %s", ref)
		}
	}
	t := maps.Clone(d.Task)
	delete(t, "description")
	h, err := yaml.Marshal(t)
	if err != nil {
		return err
	}
	b := []byte("---\n" + string(h) + "---\n" + text(d.Task["description"]))
	if err = w.write(d.Path, b, d.original, true); err != nil {
		return err
	}
	d.original = b
	return nil
}
func (w *Workspace) persist() error {
	b, err := json.Marshal(w.State)
	if err != nil {
		return err
	}
	return w.write(".state/base.json", b, nil, false)
}
func (w *Workspace) cache() error {
	if err := w.root.MkdirAll(".cache", 0700); err != nil {
		return err
	}
	b, err := json.Marshal(w.Snapshot)
	if err != nil {
		return err
	}
	return w.write(".cache/snapshot.json", b, nil, false)
}
