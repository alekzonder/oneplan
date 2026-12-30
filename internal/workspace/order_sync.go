package workspace

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Only permute occupied slots. Drafts and records outside the selection keep their local positions.
func (w *Workspace) ordered(local []string) ([]string, string) {
	if w.Order == nil {
		return nil, "module does not support importance"
	}
	values, issues := w.scores(local)
	if len(issues) > 0 {
		return nil, issues[0].Message
	}
	remote := slices.Clone(local)
	slices.SortFunc(remote, func(a, b string) int {
		if w.Order.Descending {
			return cmp.Compare(values[b], values[a])
		}
		return cmp.Compare(values[a], values[b])
	})
	return remote, ""
}

func (w *Workspace) planOrder(local []string) error {
	for _, k := range local {
		if remoteGroup(Record{Task: w.Entries[k].Base}) != w.group(k) {
			return fmt.Errorf("send the parent change for %s separately before moving siblings; keep the current importance for now", k)
		}
	}
	remote, issue := w.ordered(local)
	if issue == "" && (!w.Order.Independent || w.Fields["importance"] != "bidirectional") {
		issue = "module cannot safely reorder selected tasks"
	}
	for i, k := range local {
		e := w.Entries[k]
		e.Target = nil
		e.OrderIssue = issue
		if issue == "" && remote[i] != k {
			n, _ := strconv.Atoi(text(w.Entries[remote[i]].Base["importance"]))
			e.Target = &n
		}
	}
	return nil
}

type orderState struct {
	local, common                                                 []string
	positions                                                     []int
	changed, conflict, clone, pending, blocked, membershipChanged bool
}

// Remember membership changes before merge can move a pending sibling to a different group.
func (w *Workspace) changedGroups(next map[string]Record) map[string]bool {
	changed := map[string]bool{}
	for k, e := range w.Entries {
		if !e.Visible {
			continue
		}
		r := next[k]
		old := remoteGroup(Record{Task: e.Base})
		if !r.Selected && !r.Descendant || remoteGroup(r) != old || r.State == "closed" || r.State == "cancelled" {
			changed[old] = true
		}
	}
	return changed
}

func (w *Workspace) markDepartures(changed map[string]bool, next map[string]Record) {
	for k, e := range w.Entries {
		if w.Docs[k] == nil || e.Target == nil && e.OrderIssue == "" {
			continue
		}
		r := next[k]
		if changed[w.group(k)] || r.State == "closed" || r.State == "cancelled" {
			if e.Conflicts == nil {
				e.Conflicts = map[string]any{}
			}
			e.Conflicts["importance"] = r.Task["importance"]
		}
	}
}

func (w *Workspace) inspectOrder(group []string) orderState {
	var state orderState
	for i, k := range group {
		e := w.Entries[k]
		if e == nil {
			continue
		}
		r := w.Records[k]
		if _, ok := e.Conflicts["importance"]; ok {
			state.conflict = true
		}
		state.blocked = state.blocked || e.OrderIssue != ""
		state.pending = state.pending || e.Target != nil || e.OrderIssue != ""
		if w.pulling {
			state.clone = state.clone || e.cloned
			e.cloned = false
			state.membershipChanged = state.membershipChanged || e.Visible != (r.Selected || r.Descendant)
			state.changed = state.changed || state.membershipChanged || !equal(e.Base["importance"], r.Task["importance"])
			e.Visible = r.Selected || r.Descendant
			if strings.HasPrefix(w.Docs[k].Path, "completed/") {
				set(e.Base, "importance", r.Task["importance"])
				continue
			}
		}
		if !e.Visible {
			continue
		}
		if w.Docs[k].original != nil {
			state.common = append(state.common, k)
		}
		state.positions = append(state.positions, i)
		state.local = append(state.local, k)
	}
	return state
}

func (w *Workspace) syncOrder(group []string, explicit bool) error {
	s := w.inspectOrder(group)
	local := s.local
	if !w.pulling {
		if explicit && !s.conflict && len(local) > 1 {
			return w.planOrder(local)
		}
		return nil
	}
	// Invalid scores had no usable permutation. Replan against the corrected slots.
	replan := s.blocked && !s.membershipChanged
	conflict := s.conflict || !replan && s.changed && (explicit || s.pending) && !s.clone
	if !conflict {
		for _, k := range local {
			set(w.Entries[k].Base, "importance", w.Records[k].Task["importance"])
		}
		if s.clone {
			remote, issue := w.ordered(s.common)
			conflict = issue == "" && !slices.Equal(s.common, remote)
		}
	}
	if conflict {
		for _, k := range group {
			if e := w.Entries[k]; e != nil {
				if e.Conflicts == nil {
					e.Conflicts = map[string]any{}
				}
				e.Conflicts["importance"] = w.Records[k].Task["importance"]
			}
		}
		w.problem(group[0], fmt.Errorf("conflicting sibling order; resolve importance"))
	} else if (explicit || replan) && len(local) > 1 {
		return w.planOrder(local)
	} else if !s.pending && s.changed {
		remote, _ := w.ordered(local)
		for i, k := range remote {
			group[s.positions[i]] = k
		}
	}
	return nil
}

func (w *Workspace) resolveOrder(c Caller, k, side string) error {
	if side != "local" && side != "remote" {
		return fmt.Errorf("choose local or remote")
	}
	var local []string
	for key, e := range w.Entries {
		expected, ok := e.Conflicts["importance"]
		if !ok || w.Docs[key] == nil || w.group(key) != w.group(k) {
			continue
		}
		r, err := get(c, key)
		if err != nil {
			return err
		}
		if !equal(r.Task["importance"], expected) {
			return fmt.Errorf("remote changed; pull first")
		}
		if e.Visible && !w.closed(key) {
			local = append(local, key)
		}
		set(e.Base, "importance", expected)
		delete(e.Conflicts, "importance")
		e.Target = nil
		e.OrderIssue = ""
	}
	slices.SortFunc(local, func(a, b string) int { return cmp.Compare(rank(w.Docs[a]), rank(w.Docs[b])) })
	if side == "local" {
		if err := w.planOrder(local); err != nil {
			return err
		}
	} else {
		remote, issue := w.ordered(local)
		if issue != "" {
			return fmt.Errorf("%s", issue)
		}
		positions := make([]int, len(local))
		for i, key := range local {
			positions[i] = rank(w.Docs[key])
		}
		for i, key := range remote {
			w.Docs[key].Task["importance"] = positions[i]
		}
	}
	return w.Organize(false)
}

func remoteGroup(r Record) string {
	if p := text(r.Task["parent"]); p != "" {
		return p
	}
	if r.Task["type"] == "project" {
		return "projects"
	}
	return "tasks"
}

func members(records map[string]Record, group string) map[string]any {
	out := map[string]any{}
	for k, r := range records {
		if (r.Selected || r.Descendant) && remoteGroup(r) == group && r.State != "closed" && r.State != "cancelled" {
			out[k] = r.Task["importance"]
		}
	}
	return out
}

func (w *Workspace) expandOrders(b *Batch) {
	groups := map[string]bool{}
	selected := map[string]bool{}
	for k := range b.Selected {
		if e := w.Entries[k]; e != nil && e.Visible {
			selected[w.group(k)] = true
		}
	}
	for k, e := range w.Entries {
		if e.Target == nil || w.Docs[k] == nil {
			continue
		}
		g := w.group(k)
		if selected[g] {
			groups[g] = true
		}
	}
	for _, d := range w.orderDiagnostics() {
		if selected[d.Group] && d.Pending {
			b.OrderDiagnostics = append(b.OrderDiagnostics, d)
			delete(groups, d.Group)
		}
	}
	if len(b.OrderDiagnostics) > 0 {
		b.Problems = append(b.Problems, "No changes sent")
	}
	for _, g := range keys(groups) {
		if err := w.expandGroup(b, g); err != nil {
			b.problem(g, err)
		}
	}
}

func (w *Workspace) expandGroup(b *Batch, g string) error {
	if w.Order == nil || !w.Order.Independent || w.Fields["importance"] != "bidirectional" {
		return fmt.Errorf("module cannot safely reorder selected tasks")
	}
	if w.Missing[g] != "" {
		return fmt.Errorf("unavailable parent %s; cannot reorder", g)
	}
	for _, child := range w.Records[g].Children {
		if w.Records[child].Task == nil {
			return fmt.Errorf("unavailable sibling %s; cannot reorder", child)
		}
	}
	local := keys(members(w.Records, g))
	for _, k := range local {
		e := w.Entries[k]
		if e == nil || w.Docs[k] == nil || w.group(k) != g || !e.Visible || !equal(e.Base["importance"], w.Records[k].Task["importance"]) {
			return fmt.Errorf("incomplete reorder at %s; pull first", k)
		}
		if _, conflict := e.Conflicts["importance"]; conflict || e.OrderIssue != "" {
			return fmt.Errorf("resolve importance for %s first", k)
		}
	}
	slices.SortFunc(local, w.byPosition)
	remote, issue := w.ordered(local)
	if issue != "" {
		return fmt.Errorf("%s", issue)
	}
	if !isolateMove(local, remote, b.Selected) {
		return fmt.Errorf("ambiguous reorder; use oneplan push %s", strings.Join(remote, " "))
	}
	for i, k := range local {
		if remote[i] == k {
			continue
		}
		if !b.Selected[k] {
			b.Added[k] = true
		}
		if b.Jobs[k] == nil {
			b.Jobs[k] = Task{}
		}
		n, _ := strconv.Atoi(text(w.Entries[remote[i]].Base["importance"]))
		b.Jobs[k]["importance"] = n
	}
	return nil
}

// Preserve unselected siblings' relative order. At each selected sibling the
// preceding unselected keys must form a prefix of their confirmed order.
func isolateMove(local, remote []string, selected map[string]bool) bool {
	others := slices.DeleteFunc(slices.Clone(remote), func(k string) bool { return selected[k] })
	position := map[string]int{}
	for i, k := range others {
		position[k] = i + 1
	}
	count, farthest := 0, 0
	for i, k := range local {
		if selected[k] {
			if farthest != count {
				return false
			}
			continue
		}
		farthest = max(farthest, position[k])
		local[i] = others[count]
		count++
	}
	return true
}
