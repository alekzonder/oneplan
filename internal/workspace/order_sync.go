package workspace

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/alekzonder/oneplan/pkg/module"
)

// Only permute occupied slots. Drafts and records outside the selection keep their local positions.
func (w *Workspace) ordered(local []string) ([]string, string) {
	if w.Order == nil {
		return nil, "module does not support importance"
	}
	values := map[string]int{}
	seen := map[int]bool{}
	for _, k := range local {
		n, err := strconv.Atoi(text(w.Entries[k].Base["importance"]))
		if err != nil || n < w.Order.Min || n > w.Order.Max || seen[n] {
			return nil, "importance missing, out of range or duplicated"
		}
		values[k] = n
		seen[n] = true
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

func (w *Workspace) planOrder(local []string) {
	remote, issue := w.ordered(local)
	for _, k := range local {
		if remoteGroup(Record{Task: w.Entries[k].Base}) != w.group(k) {
			issue = "sync parent changes before reordering"
		}
	}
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
}

type orderState struct {
	local, common                     []string
	positions                         []int
	changed, conflict, clone, pending bool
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
		if !r.Selected || remoteGroup(r) != old || r.State == "closed" || r.State == "cancelled" {
			changed[old] = true
		}
	}
	return changed
}

func (w *Workspace) markDepartures(changed map[string]bool, next map[string]Record) {
	for k, e := range w.Entries {
		if w.Docs[k] == nil || e.Target == nil {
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
		state.pending = state.pending || e.Target != nil || e.OrderIssue != ""
		if w.pulling {
			state.clone = state.clone || e.cloned
			e.cloned = false
			state.changed = state.changed || e.Visible != r.Selected || !equal(e.Base["importance"], r.Task["importance"])
			e.Visible = r.Selected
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
			w.planOrder(local)
		}
		return nil
	}
	conflict := s.conflict || s.changed && (explicit || s.pending) && !s.clone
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
	} else if explicit && len(local) > 1 {
		w.planOrder(local)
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
		w.planOrder(local)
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
		if r.Selected && remoteGroup(r) == group && r.State != "closed" && r.State != "cancelled" {
			out[k] = r.Task["importance"]
		}
	}
	return out
}

func (w *Workspace) verifyGroup(fresh module.Response, g string, group []string, jobs map[string]Task) error {
	if fresh.Partial || !equal(members(fresh.Records, g), members(w.Records, g)) {
		return fmt.Errorf("selection or importance changed; pull first")
	}
	if w.Order == nil || !w.Order.Independent || w.Fields["importance"] != "bidirectional" {
		return fmt.Errorf("module cannot safely reorder selected tasks")
	}
	slots := map[string]bool{}
	for _, k := range group {
		slots[text(fresh.Records[k].Task["importance"])] = true
	}
	for _, k := range group {
		r := fresh.Records[k]
		n, ok := jobs[k]["importance"].(int)
		if !ok || !slots[strconv.Itoa(n)] || n < w.Order.Min || n > w.Order.Max || !r.Selected || remoteGroup(r) != g || w.Docs[k] == nil || w.group(k) != g || w.closed(k) || r.Version != w.Records[k].Version || !equal(r.Task, w.Records[k].Task) {
			return fmt.Errorf("unsafe importance change for %s; pull first", k)
		}
		delete(slots, strconv.Itoa(n))
	}
	return nil
}
func (w *Workspace) verifyOrders(c Caller, jobs map[string]Task) {
	groups := map[string][]string{}
	for k, e := range w.Entries {
		if e.Target != nil {
			g := remoteGroup(w.Records[k])
			groups[g] = append(groups[g], k)
		}
	}
	if len(groups) == 0 {
		return
	}
	fresh, err := c.Call("pull", module.Request{Keys: keys(w.Entries)})
	for g, group := range groups {
		problem := err
		if problem == nil {
			problem = w.verifyGroup(fresh, g, group, jobs)
		}
		if problem != nil {
			w.problem(g, problem)
			for _, k := range group {
				delete(jobs[k], "importance")
			}
		}
	}
}
