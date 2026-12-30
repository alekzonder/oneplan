package workspace

import (
	"encoding/json"
	"os"
	"testing"
)

func TestLayoutSwap(t *testing.T) {
	for _, mode := range []string{"apply", "interrupted"} {
		t.Run(mode, func(t *testing.T) {
			t.Chdir(t.TempDir())
			putFile(t, "oneplan.yaml", "")
			const a = "tasks/first/0000-task.md"
			const b = "tasks/second/0000-task.md"
			const first = "---\nid: aaaa\ncustom: [1, 2]\n---\nbody"
			const second = "---\nid: bbbb\n---\n"
			putFile(t, a, first)
			putFile(t, b, second)
			putFile(t, "tasks/first/docs/a.md", "A")
			putFile(t, "tasks/second/docs/b.md", "B")
			w := openStorage(t)
			paths := map[string]string{"aaaa": b, "bbbb": a}
			if err := w.validateLayout(paths); err != nil {
				t.Fatal(err)
			}
			expectFile(t, a, first)
			if mode == "interrupted" {
				moves, err := w.layoutMoves(paths)
				if err != nil {
					t.Fatal(err)
				}
				data, err := json.Marshal(moves)
				if err != nil {
					t.Fatal(err)
				}
				putFile(t, journal, string(data))
				if err = w.install(moves); err != nil {
					t.Fatal(err)
				}
				w.Close()
				openStorage(t)
				expectFile(t, a, first)
				expectFile(t, b, second)
				expectFile(t, "tasks/first/docs/a.md", "A")
				expectFile(t, "tasks/second/docs/b.md", "B")
				return
			}
			if err := w.applyLayout(paths); err != nil {
				t.Fatal(err)
			}
			expectFile(t, b, first)
			expectFile(t, a, second)
			expectFile(t, "tasks/second/docs/a.md", "A")
			expectFile(t, "tasks/first/docs/b.md", "B")
			if moves, err := w.layoutMoves(paths); err != nil || len(moves) != 0 {
				t.Fatal(moves, err)
			}
		})
	}
}
func TestLayoutSafety(t *testing.T) {
	t.Chdir(t.TempDir())
	putFile(t, "oneplan.yaml", "")
	const path = "projects/b/one.md"
	const original = "---\nid: aaaa\nextra: foo\n---\nbody"
	putFile(t, path, original)
	w := openStorage(t)
	w.Docs["aaaa"].Task["title"] = "changed"
	putFile(t, "tasks/taken.md", "other")
	if err := os.Symlink("../ideas", "tasks/alias"); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"tasks/taken.md", "tasks/../oneplan.yaml", "tasks/alias/x.md", "tasks/docs/notes.md"} {
		if w.applyLayout(map[string]string{"aaaa": target}) == nil {
			t.Fatal("accepted", target)
		}
		expectFile(t, path, original)
		expectFile(t, "tasks/taken.md", "other")
	}
	if err := os.Remove("tasks/alias"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("tasks/taken.md"); err != nil {
		t.Fatal(err)
	}
	putFile(t, path, "concurrent")
	paths := map[string]string{"aaaa": "tasks/new.md"}
	if w.applyLayout(paths) == nil {
		t.Fatal("missed edit")
	}
	expectFile(t, path, "concurrent")
	putFile(t, path, original)
	if err := w.applyLayout(paths); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("projects/b"); !os.IsNotExist(err) {
		t.Fatal("empty directory left behind")
	}
	if err := w.scan(); err != nil {
		t.Fatal(err)
	}
	d := w.Docs["aaaa"]
	if d.Path != "tasks/new.md" || d.Task["extra"] != "foo" || d.Task["description"] != "body" || d.Task["title"] != "changed" {
		t.Fatal(d)
	}
}
