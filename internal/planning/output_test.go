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

func TestPlanningText(t *testing.T) {
	v := snapshot()
	v.add("P", "", 1)
	v.add("A", "P", 1)
	v.add("B", "P", 2, "A")
	v.Local["A"]["title"] = "Build API"
	v.Remote["A"].Task["title"] = "Build API"
	v.Local["B"]["description"] = "## Test cases\n"
	v.Remote["B"].Task["description"] = v.Local["B"]["description"]
	for _, tc := range []struct{ name, key, want string }{
		{"ready", "", "A  Build API  ·  P"},
		{"explain", "B", "waits for A  Build API [open]"},
		{"blocked", "", "Outside the queue"},
		{"show", "B", "Requires: A  Build API"},
		{"show", "B", "## Test cases"},
		{"tree", "", "├─ A  Build API"},
		{"dep tree", "B", "└─ A  Build API"},
		{"dep list", "", "B  B\n  ↳ requires A  Build API"},
		{"dep cycles", "", "No cycles found."},
		{"overview", "", "Ready to start: 1\nTotal tasks: 3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := options{depth: -1}
			result, err := v.query(tc.name, tc.key, opts)
			if err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			if err = v.print(&b, tc.name, result, opts); err != nil || !strings.Contains(b.String(), tc.want) || strings.Contains(b.String(), "planning=") {
				t.Fatal(b.String(), err)
			}
		})
	}
}

func TestEmptyPlanningText(t *testing.T) {
	v := snapshot()
	for name, want := range map[string]string{"ready": "No tasks ready.", "blocked": "No tasks excluded", "tree": "No tasks.", "dep list": "No dependencies."} {
		var b bytes.Buffer
		if err := v.print(&b, name, report{}, options{}); err != nil || !strings.Contains(b.String(), want) {
			t.Fatal(name, b.String(), err)
		}
	}
}

func TestTreeTextBranches(t *testing.T) {
	var b bytes.Buffer
	printTree(&b, []row{{Key: "A"}, {Key: "B", Depth: 1}, {Key: "C", Depth: 2}, {Key: "D", Depth: 1}, {Key: "E", Depth: 2}}, true)
	for _, want := range []string{"Tasks waiting", "├─ B", "│  └─ C", "└─ D", "   └─ E"} {
		if !strings.Contains(b.String(), want) {
			t.Fatal(b.String())
		}
	}
}
