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

	"github.com/alekzonder/oneplan/internal/planning"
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
	Group      string `json:",omitempty"`
	Path       string
	Base       Task
	Local      Task
	Warning    string
	Conflicts  map[string]any
	Target     *int
	OrderIssue string
	cloned     bool
	Visible    bool
}
type State struct {
	Order   *module.Order
	Entries map[string]*Entry
	Pending map[string]string
	Fields  map[string]string
}
type Snapshot struct {
	Scale   *module.Order
	Time    string
	Records map[string]Record
	Missing map[string]string
}
type Workspace struct {
	config             planning.Config
	expanded, explicit map[string]bool
	issues, preview    map[string]string
	pulling, human     bool
	root               *os.Root
	lock               *os.File
	Docs               map[string]*Document
	ids                map[string]*Document
	created            string
	State
	Snapshot
	Log      []string
	Problems []string
}

const config = `module: yandex-tracker
params:
  api_url: ${TRACKER_API_URL}
  timeout: 20s
  page_size: 50
  language: en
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
		p := filepath.Join(dir, "oneplan.yaml")
		i, err := os.Lstat(p)
		if err == nil && i.Mode().IsRegular() {
			return dir, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(dir) == dir {
			return "", fs.ErrNotExist
		}
		dir = filepath.Dir(dir)
	}
}

func Init() error {
	_, err := initWorkspace()
	return err
}

const stateDir = ".oneplan/state"
const cacheDir = ".oneplan/cache"

var trees = []string{"tasks", "projects", "completed", "unresolved"}

func ensureDir(r *os.Root, path string) error {
	for p := path; p != "."; p = filepath.Dir(p) {
		i, err := r.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !i.IsDir() {
			return fmt.Errorf("expected directory: %s", p)
		}
	}
	return r.MkdirAll(path, 0700)
}
func initWorkspace() (bool, error) {
	p, err := find()
	if errors.Is(err, fs.ErrNotExist) {
		p = "."
	} else if err != nil {
		return false, err
	}
	r, err := os.OpenRoot(p)
	if err != nil {
		return false, err
	}
	defer func() { _ = r.Close() }()
	for _, dir := range append(trees, "ideas", stateDir, cacheDir, ".vscode") {
		if err = ensureDir(r, dir); err != nil {
			return false, err
		}
	}
	if _, err = createOnce(r, "oneplan.yaml", config); err != nil {
		return false, err
	}
	if err = ignoreState(r); err != nil {
		return false, err
	}
	return createOnce(r, ".vscode/settings.json", `{
  "explorer.sortOrder": "mixed"
}
`)
}
func createOnce(r *os.Root, path, data string) (bool, error) {
	f, err := r.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		i, err := r.Lstat(path)
		if err != nil {
			return false, err
		}
		if !i.Mode().IsRegular() {
			return false, fmt.Errorf("expected regular file: %s", path)
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}
	_, err = f.WriteString(data)
	return false, errors.Join(err, f.Close())
}
func ignoreState(r *os.Root) error {
	const path = ".gitignore"
	const rule = "/.oneplan/"
	exists, err := createOnce(r, path, rule+"\n")
	if err != nil || !exists {
		return err
	}
	b, err := r.ReadFile(path)
	if err != nil {
		return err
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if strings.TrimSpace(line) == rule {
			return nil
		}
	}
	f, err := r.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString("\n" + rule + "\n")
	return errors.Join(err, f.Close())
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
	if err := ensureDir(w.root, stateDir); err != nil {
		return err
	}
	f, err := w.root.OpenFile(stateDir+"/lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	w.lock = f
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("workspace busy: %w", err)
	}
	if err = w.recoverLayout(); err != nil {
		return err
	}
	for path, v := range map[string]any{stateDir + "/base.json": &w.State, cacheDir + "/snapshot.json": &w.Snapshot} {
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
	data, err := w.root.ReadFile("oneplan.yaml")
	if err != nil {
		return err
	}
	var cfg struct{ Planning planning.Config }
	if err = yaml.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("invalid planning configuration in oneplan.yaml: %w", err)
	}
	w.config = cfg.Planning
	return w.scan()
}
func (w *Workspace) Close() {
	if w.lock != nil {
		_ = w.lock.Close()
	}
	_ = w.root.Close()
}
func (w *Workspace) scan() error {
	w.Docs = map[string]*Document{}
	w.ids = map[string]*Document{}
	w.expanded = map[string]bool{}
	w.explicit = map[string]bool{}
	w.issues = map[string]string{}
	var missing []*Document
	for _, tree := range trees {
		if _, err := w.root.Lstat(tree); os.IsNotExist(err) {
			continue
		}
		err := fs.WalkDir(w.root.FS(), tree, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "docs" {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("expected regular file: %s", path)
			}
			if !strings.HasSuffix(path, ".md") {
				return nil
			}
			raw, err := w.root.ReadFile(path)
			if err != nil {
				return err
			}
			t, err := parse(raw)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			doc := &Document{path, t, raw}
			if k := text(t["key"]); k != "" {
				if old := w.Docs[k]; old != nil {
					return fmt.Errorf("duplicate %s in %s and %s", k, path, old.Path)
				}
				w.Docs[k] = doc
			}
			if t["id"] == nil {
				missing = append(missing, doc)
			} else if err = w.assignID(doc); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, d := range missing {
		if err := w.assignID(d); err != nil {
			return err
		}
	}
	for id, d := range w.ids {
		k := text(d.Task["key"])
		if w.Docs[id] != nil {
			return fmt.Errorf("task ID %s matches a remote key", id)
		}
		if k == "" {
			k = id
			w.Docs[k] = d
		}
		if containerFile(d.Path) {
			w.expanded[k] = true
		}
	}
	return nil
}
func validReference(ref string) bool {
	return ref != "" && ref != "." && ref != ".." && !strings.ContainsAny(ref, "/\\ \t\n\r") && !strings.HasSuffix(strings.ToLower(ref), ".md")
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
	for _, field := range []string{"id", "key", "parent"} {
		if v, ok := t[field]; ok && (field != "parent" || v != nil) {
			if ref, ok := v.(string); !ok || !validReference(ref) {
				return nil, fmt.Errorf("invalid %s", field)
			}
		}
	}
	if val, ok := t["depends_on"]; ok {
		if _, ok := val.([]any); !ok {
			return nil, errors.New("depends_on must be a list")
		}
		for _, x := range val.([]any) {
			if s, ok := x.(string); !ok || !validReference(s) {
				return nil, errors.New("invalid dependency")
			}
		}
	}
	if roles, ok := t["projects"]; ok {
		primary, other, err := module.ParseProjects(roles)
		if err != nil {
			return nil, err
		}
		t["projects"] = module.ProjectRoles(primary, other)
	}
	t["description"] = body
	return t, nil
}
func (w *Workspace) write(path string, b []byte, exclusive bool) error {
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
	if exclusive {
		return w.root.Link(tmp, path)
	}
	return w.root.Rename(tmp, path)
}
func (w *Workspace) dirty(d *Document) bool {
	if d.original == nil {
		return true
	}
	before, err := parse(d.original)
	if err != nil {
		return true
	}
	a, errA := json.Marshal(before)
	b, errB := json.Marshal(d.Task)
	return errA != nil || errB != nil || !bytes.Equal(a, b)
}
func render(d *Document) ([]byte, error) {
	if k, ok := d.Task["key"]; ok && !validReference(text(k)) {
		return nil, fmt.Errorf("invalid key: %v", k)
	}
	for _, ref := range list(d.Task["depends_on"]) {
		if !validReference(ref) {
			return nil, fmt.Errorf("invalid dependency: %s", ref)
		}
	}
	if ref := text(d.Task["parent"]); ref != "" && !validReference(ref) {
		return nil, fmt.Errorf("invalid parent: %s", ref)
	}
	t := maps.Clone(d.Task)
	delete(t, "description")
	h, err := yaml.Marshal(t)
	if err != nil {
		return nil, err
	}
	return []byte("---\n" + string(h) + "---\n" + text(d.Task["description"])), nil
}
func (w *Workspace) persist() error {
	b, err := json.Marshal(w.State)
	if err != nil {
		return err
	}
	return w.write(stateDir+"/base.json", b, false)
}
func (w *Workspace) cache() error {
	if err := ensureDir(w.root, cacheDir); err != nil {
		return err
	}
	b, err := json.Marshal(w.Snapshot)
	if err != nil {
		return err
	}
	return w.write(cacheDir+"/snapshot.json", b, false)
}
