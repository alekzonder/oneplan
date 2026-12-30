package workspace

import (
	"bytes"
	"strings"
	"testing"
)

func TestHumanReport(t *testing.T) {
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Edit("create", "Only local", Task{}))
	mustSync(t, w.Edit("update", "A", Task{"title": "Updated"}))
	w.Entries["B"].Conflicts = map[string]any{"title": "Remote version", "importance": 17}
	w.Pending[w.created] = "NEW-1"
	for _, diff := range []bool{false, true} {
		var b bytes.Buffer
		w.printReport(&b, w.report(diff), diff, false)
		s := b.String()
		for _, want := range []string{"Local drafts (1)", "Conflict: title", "Pending publication:", "(A)  Updated"} {
			if !strings.Contains(s, want) {
				t.Fatal(s)
			}
		}
		if diff != strings.Contains(s, "Local position:") || diff != strings.Contains(s, "title: A → Updated") || diff != strings.Contains(s, "Remote: Remote version") || diff == strings.Contains(s, "Only local") {
			t.Fatal(s)
		}
	}
}
