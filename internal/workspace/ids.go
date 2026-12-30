package workspace

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"regexp"
	"strings"
)

var shortID = regexp.MustCompile("^[a-z2-7]{4}$")

func (w *Workspace) assignID(d *Document) error {
	if w.ids == nil {
		w.ids = map[string]*Document{}
	}
	id := text(d.Task["oneplan_id"])
	if id != "" {
		if !shortID.MatchString(id) {
			return fmt.Errorf("%s: invalid oneplan_id %q", d.Path, id)
		}
		if other := w.ids[id]; other != nil && other.Path != d.Path {
			return fmt.Errorf("duplicate ID %s in %s and %s", id, other.Path, d.Path)
		}
	} else {
		for attempt := 0; attempt < 1<<20; attempt++ {
			if d.original == nil {
				id = strings.ToLower(rand.Text()[:4])
			} else {
				// Legacy documents need repeatable IDs without rewriting files on list.
				sum := sha256.Sum256(fmt.Appendf(nil, "%s:%d", d.Path, attempt))
				id = strings.ToLower(base32.StdEncoding.EncodeToString(sum[:])[:4])
			}
			if w.ids[id] == nil && w.Docs[id] == nil {
				break
			}
			id = ""
		}
		if id == "" {
			return fmt.Errorf("no free task IDs")
		}
		d.Task["oneplan_id"] = id
	}
	if w.Docs[id] != nil {
		return fmt.Errorf("task ID %s matches a remote key", id)
	}
	w.ids[id] = d
	return nil
}
