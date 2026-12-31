package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func putFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func expectFile(t *testing.T, path, data string) {
	t.Helper()
	if b, err := os.ReadFile(path); err != nil || string(b) != data {
		t.Fatalf("%s: %q, %v", path, b, err)
	}
}
func openStorage(t *testing.T) *Workspace {
	t.Helper()
	w, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	return w
}
func TestInitAndDiscovery(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	putFile(t, ".gitignore", "vendor/")
	if exists, err := initWorkspace(); err != nil || exists {
		t.Fatal(exists, err)
	}
	if b, err := os.ReadFile(".vscode/settings.json"); err != nil || !strings.Contains(string(b), `"explorer.sortOrder": "mixed"`) {
		t.Fatal(string(b), err)
	}
	if data, err := os.ReadFile("oneplan.yaml"); err != nil || !strings.Contains(string(data), "api_url: ${TRACKER_API_URL}") {
		t.Fatal(string(data), err)
	}
	putFile(t, ".vscode/settings.json", "// custom")
	putFile(t, "oneplan.yaml", "module: custom")
	putFile(t, "projects/nested/docs/notes.md", "text")
	putFile(t, "ideas/free.md", "No YAML here")
	t.Chdir("projects/nested")
	if exists, err := initWorkspace(); err != nil || !exists {
		t.Fatal(exists, err)
	}
	w := openStorage(t)
	if w.root.Name() != dir || len(w.Docs) != 0 {
		t.Fatal(w.root.Name(), w.Docs)
	}
	t.Chdir(dir)
	expectFile(t, ".gitignore", "vendor/\n/.oneplan/\n")
	expectFile(t, "oneplan.yaml", "module: custom")
	expectFile(t, ".vscode/settings.json", "// custom")
	expectFile(t, "projects/nested/docs/notes.md", "text")
	for _, path := range []string{"tasks", "projects", "ideas", "completed", cacheDir, stateDir} {
		if i, err := os.Stat(path); err != nil || !i.IsDir() {
			t.Fatal(path, err)
		}
	}
}
func TestBadReferences(t *testing.T) {
	for _, line := range []string{"parent: ../a.md", "parent: /tmp/x", "parent: [aaaa]", "depends_on: [file.md]", "depends_on: [a/b]", "depends_on: abc", "depends_on: [null]", "key: ../../temp"} {
		if _, err := parse([]byte("---\n" + line + "\n---\n")); err == nil {
			t.Fatal(line)
		}
	}
}
func TestScanIdentity(t *testing.T) {
	t.Chdir(t.TempDir())
	putFile(t, "oneplan.yaml", "")
	const path = "tasks/manual.md"
	const original = "---\ntitle: Manual\n---\n"
	putFile(t, path, original)
	w := openStorage(t)
	var id string
	for k := range w.Docs {
		id = k
	}
	w.Close()
	w = openStorage(t)
	if !shortID.MatchString(id) || w.Docs[id] == nil || !w.dirty(w.Docs[id]) {
		t.Fatal(id, w.Docs)
	}
	expectFile(t, path, original)
	putFile(t, path, "---\nid: abcd\nkey: A-1\n---\n")
	if err := w.scan(); err != nil || w.ids["abcd"] != w.Docs["A-1"] {
		t.Fatal(err, w.Docs)
	}
	for _, fields := range []string{"id: abcd", "id: bad", "key: A-1", "key: abcd"} {
		putFile(t, "completed/copy.md", "---\n"+fields+"\n---\n")
		if w.scan() == nil {
			t.Fatal("accepted", fields)
		}
	}
	if err := os.Remove("completed/copy.md"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("manual.md", "tasks/link.md"); err != nil {
		t.Fatal(err)
	}
	if w.scan() == nil {
		t.Fatal("accepted symlink")
	}
}
func TestDirtyMetadata(t *testing.T) {
	raw := []byte("---\nid: aaaa\nparent: null\nimportance: 1\ndepends_on: [bbbb]\n---\n")
	task, err := parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	w := Workspace{}
	d := &Document{Task: task, original: raw}
	task["importance"] = float64(1)
	task["depends_on"] = []string{"bbbb"}
	if w.dirty(d) {
		t.Fatal("equivalent metadata changed")
	}
	delete(task, "parent")
	if !w.dirty(d) {
		t.Fatal("missing parent differs from explicit null")
	}
}
