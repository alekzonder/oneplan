package planning

import (
	"bytes"
	"strings"
	"testing"
)

func TestGraphText(t *testing.T) {
	v := snapshot()
	v.add("A", "", 1)
	v.add("B", "", 2, "A")
	v.add("C", "", 3, "A")
	v.Local["A"]["id"] = "meoz"
	v.Local["A"]["title"] = "Build API"
	v.Remote["A"].Task["title"] = "Build API"
	result, err := v.query("graph", "", options{})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	result.printGraph(&b)
	s := b.String()
	if strings.Count(s, "Stage 2") != 1 || strings.Count(s, "↳ requires meoz (A)  Build API [ready]") != 2 || strings.Count(s, "blocked") != 2 || strings.Contains(s, "planning=") {
		t.Fatal(s)
	}
	v.add("D", "", 4, "missing")
	result, err = v.query("graph", "D", options{})
	if err != nil {
		t.Fatal(err)
	}
	b.Reset()
	result.printGraph(&b)
	if !strings.Contains(b.String(), "Unresolved dependencies") || !strings.Contains(b.String(), "requires missing [unknown]") {
		t.Fatal(b.String())
	}
}

func TestCheckText(t *testing.T) {
	v := snapshot()
	v.add("A", "", 1)
	v.add("B", "", 2, "A")
	v.Layout = map[string]Change{"A": {"p/old.md", "p/new.md"}, "B": {"a/b.md", "c/b.md"}}
	v.Conflicts = map[string]string{"B": "[title]"}
	result, err := v.query("check", "", options{})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	err = v.printCheck(&b, result)
	s := b.String()
	if err == nil || !strings.Contains(err.Error(), "oneplan organize --dry-run") || !strings.Contains(s, "Rename old.md → new.md") || !strings.Contains(s, "a/b.md") || !strings.Contains(s, "c/b.md") || !strings.Contains(s, "Sync conflict: [title]") || strings.Contains(s, "waits for") || strings.Contains(s, "planning=") {
		t.Fatal(s, err)
	}
	if result.Tasks[0].Warnings[0] != "run oneplan organize: p/new.md" {
		t.Fatal(result.Tasks)
	}
	b.Reset()
	if err = v.printCheck(&b, report{}); err != nil || b.String() != "No issues found.\n" {
		t.Fatal(b.String(), err)
	}
}
