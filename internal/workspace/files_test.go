package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	file := ".oneplan/tasks/old.md"
	if err := os.WriteFile(file, []byte("---\ntracker: https://tracker.yandex.ru/A-1\nplanner_status: READY\ncustom: hi\n---\n# Title\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	w, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	d := w.Docs["A-1"]
	if d == nil || d.Task["planning_status"] != "ready" {
		t.Fatal(d)
	}
	if err = os.WriteFile(file, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if w.save(d) == nil {
		t.Fatal("overwrote concurrent edit")
	}
	if err = os.Symlink(filepath.Join(dir, "other"), ".oneplan/tasks/bad.md"); err != nil {
		t.Fatal(err)
	}
	if w.scan() == nil {
		t.Fatal("accepted symlink")
	}
}
func TestLocalReferences(t *testing.T) {
	for _, ref := range []string{"../../outside.md", "/tmp/outside.md", "../.state/hidden.md"} {
		if validReference("tasks/a.md", ref) {
			t.Fatal(ref)
		}
	}
	if !validReference("tasks/sub/b.md", "../a.md") {
		t.Fatal("valid relative reference rejected")
	}
}

func TestLegacyAndCopiedID(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	const path = ".oneplan/tasks/old.md"
	const original = "---\ntitle: Old\n---\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	var id string
	for range 2 {
		w, err := Open()
		if err != nil {
			t.Fatal(err)
		}
		got := text(w.Docs["tasks/old.md"].Task["oneplan_id"])
		if !shortID.MatchString(got) || id != "" && got != id {
			t.Fatal(got, id)
		}
		id = got
		w.Close()
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != original {
		t.Fatal("read rewrote old file")
	}
	for _, p := range []string{path, ".oneplan/tasks/copy.md"} {
		if err := os.WriteFile(p, []byte("---\noneplan_id: "+id+"\ntitle: Old\n---\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if w, err := Open(); err == nil {
		w.Close()
		t.Fatal("duplicate id accepted")
	}
}
