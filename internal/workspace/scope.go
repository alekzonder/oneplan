package workspace

import "fmt"

type Scope struct {
	Selected map[string]bool
	Skipped  map[string]string
	tree     string
	all      bool
	branch   map[string]bool
}

func (w *Workspace) Scope(args []string, tree string, skip bool) (Scope, error) {
	s := Scope{Selected: map[string]bool{}, Skipped: map[string]string{}, tree: tree}
	if tree != "" && len(args) != 0 {
		return s, fmt.Errorf("choose either tasks or --tree")
	}
	if tree == "" {
		if len(args) == 0 {
			s.all = true
			args = keys(w.Docs)
		}
		for _, arg := range args {
			k := w.ID(arg)
			if w.Docs[k] == nil {
				return s, fmt.Errorf("unknown task %s", arg)
			}
			s.Selected[k] = true
		}
		return s, nil
	}
	root := w.ID(tree)
	if w.Docs[root] == nil && w.Missing[root] == "" && w.Records[root].Task == nil {
		return s, fmt.Errorf("unknown task %s", tree)
	}
	s.branch = map[string]bool{}
	local, remote := map[string][]string{}, map[string][]string{}
	for k := range w.Docs {
		p := w.layoutParent(k)
		local[p] = append(local[p], k)
	}
	for k, r := range w.Records {
		p := text(r.Task["parent"])
		if p == "" && projectRecord(w.groupFor(k, r.Task)) {
			p = w.groupFor(k, r.Task)
		}
		remote[p] = append(remote[p], k)
		remote[k] = append(remote[k], r.Children...)
	}
	// Keep separate visited sets so a move cannot join two unrelated paths.
	for _, children := range []map[string][]string{local, remote} {
		seen := map[string]bool{}
		queue := []string{root}
		for len(queue) > 0 {
			k := queue[0]
			queue = queue[1:]
			if seen[k] {
				continue
			}
			seen[k] = true
			s.branch[k] = true
			reason := w.Missing[k]
			if reason == "" && w.Docs[k] == nil && w.Records[k].Task == nil {
				reason = "unconfirmed child"
			}
			if reason != "" {
				s.Skipped[k] = reason + "; descendants unknown"
				if !skip {
					return s, fmt.Errorf("%s unavailable (%s); use --skip-unavailable", k, s.Skipped[k])
				}
				continue
			}
			if w.Docs[k] != nil {
				s.Selected[k] = true
			}
			queue = append(queue, children[k]...)
		}
	}
	return s, nil
}
