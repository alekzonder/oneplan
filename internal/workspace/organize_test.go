package workspace

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestWideGroup(t *testing.T) {
	w := Workspace{Docs: map[string]*Document{}}
	for n := 1; n <= 10000; n++ {
		k := fmt.Sprintf("%04x", n)
		w.Docs[k] = &Document{Task: Task{"id": k, "importance": n}}
	}
	numbers, err := w.number()
	if err != nil || numbers["0001"] != "00001-" || numbers["2710"] != "10000-" {
		t.Fatal(err, numbers["0001"], numbers["2710"])
	}
}

func TestManualPositions(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	for i, k := range []string{"aaaa", "bbbb", "cccc", "dddd"} {
		path := fmt.Sprintf("tasks/%04d-x-%s.md", i+1, k)
		data := fmt.Sprintf("---\nid: %s\nimportance: %d\ntitle: X\nowner: me\n---\nnotes", k, min(i+1, 2))
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	w, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err = w.Organize(true); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat("tasks/0003-x-cccc.md"); err != nil {
		t.Fatal(err)
	}
	if err = w.Organize(false); err != nil {
		t.Fatal(err)
	}
	for i, k := range []string{"aaaa", "cccc", "dddd", "bbbb"} {
		b, err := os.ReadFile(fmt.Sprintf("tasks/%04d-x-%s.md", i+1, k))
		if err != nil || !strings.Contains(string(b), "owner: me") || !strings.HasSuffix(string(b), "notes") {
			t.Fatal(err, string(b))
		}
	}
}

func TestCompletionYears(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	w, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for i, k := range []string{"aaaa", "bbbb"} {
		task := Task{"id": k, "title": "X", "status": "done", "completed_at": fmt.Sprintf("%d-01-01T00:00:00Z", 2025+i)}
		if i > 0 {
			task["parent"] = "aaaa"
		}
		w.Docs[k] = &Document{Task: task}
	}
	if err = w.Organize(false); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"completed/2025/tasks/x-aaaa/0000-task.md", "completed/2026/tasks/x-aaaa/0001-x-bbbb.md"} {
		if _, err = os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
}
