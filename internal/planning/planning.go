// Package planning evaluates a local plan against its last verified snapshot.
package planning

import (
	"cmp"
	"maps"
	"slices"
	"strconv"

	"github.com/alekzonder/oneplan/pkg/module"
)

type Change struct{ From, To string }

type View struct {
	Layout    map[string]Change
	Aliases   map[string]string
	Local     map[string]module.Task
	Remote    map[string]module.Record
	Conflicts map[string]string
	Warnings  map[string]string
	Time      string
}

type row struct {
	waits    map[int]string
	issues   []string
	ID       string      `json:"id,omitempty"`
	Key      string      `json:"key"`
	Title    string      `json:"title"`
	State    string      `json:"state,omitempty"`
	Planning string      `json:"planning_status,omitempty"`
	Context  bool        `json:"context,omitempty"`
	Ready    bool        `json:"ready"`
	Path     []int       `json:"path,omitempty"`
	Projects []string    `json:"projects,omitempty"`
	Reasons  []string    `json:"reasons,omitempty"`
	Warnings []string    `json:"warnings,omitempty"`
	Depends  []string    `json:"depends_on,omitempty"`
	Parent   string      `json:"parent,omitempty"`
	Depth    int         `json:"depth,omitempty"`
	Stage    int         `json:"stage,omitempty"`
	Task     module.Task `json:"task,omitempty"`
}

func parent(t module.Task) string { return module.Text(t["parent"]) }
func deps(t module.Task) []string { return module.Strings(t["depends_on"]) }

// Cycles follows parent edges because tasks inherit every ancestor's blockers.
func Cycles(tasks map[string]module.Task) [][]string {
	var cycles [][]string
	var stack []string
	seen := map[string]bool{}
	var walk func(string)
	walk = func(k string) {
		if seen[k] {
			if i := slices.Index(stack, k); i >= 0 {
				cycles = append(cycles, append(slices.Clone(stack[i:]), k))
			}
			return
		}
		seen[k] = true
		stack = append(stack, k)
		if p := parent(tasks[k]); p != "" {
			walk(p)
		}
		for _, dep := range deps(tasks[k]) {
			walk(dep)
		}
		stack = stack[:len(stack)-1]
	}
	for _, k := range slices.Sorted(maps.Keys(tasks)) {
		walk(k)
	}
	return cycles
}

func (v View) snapshot() map[string]module.Task {
	tasks := make(map[string]module.Task, len(v.Remote))
	for k, r := range v.Remote {
		tasks[k] = r.Task
	}
	return tasks
}

func (v View) draft(k string) bool {
	return v.Local[k] != nil && module.Text(v.Local[k]["key"]) == ""
}

func (v View) execution(k string) string {
	if v.draft(k) {
		switch status := module.Text(v.Local[k]["status"]); status {
		case "open", "in_progress", "done", "cancelled":
			return status
		default:
			return "unknown"
		}
	}
	return cmp.Or(v.Remote[k].State, "unknown")
}

func completed(state string) bool {
	return state == "closed" || state == "cancelled" || state == "done"
}

type children struct{ active bool }

func (v View) children() map[string]children {
	out := map[string]children{}
	add := func(p, k string) {
		if p == "" {
			return
		}
		out[p] = children{active: out[p].active || !completed(v.execution(k))}
	}
	for k, r := range v.Remote {
		add(parent(r.Task), k)
		for _, child := range r.Children {
			add(k, child)
		}
	}
	for k, t := range v.Local {
		add(parent(t), k)
	}
	return out
}

func (v View) assess(key string, parents map[string]children) row {
	l := v.Local[key]
	r, ok := v.Remote[key]
	item := row{ID: module.Text(l["id"]), Key: key, Title: module.Text(l["title"]), State: v.execution(key), Planning: module.Text(l["planning_status"]), Parent: parent(l)}
	if l == nil {
		item.Title = module.Text(r.Task["title"])
		item.Parent = parent(r.Task)
		item.Context = !r.Selected
		item.Reasons = append(item.Reasons, "missing document")
	}
	if item.Planning != "ready" {
		item.Reasons = append(item.Reasons, "planning_status is not ready")
	}
	if !v.draft(key) && (!ok || !r.Selected) {
		item.Reasons = append(item.Reasons, "outside snapshot selection")
	}
	if item.State != "open" {
		item.Reasons = append(item.Reasons, "execution state is not open")
	}
	if c, has := parents[key]; has {
		item.Reasons = append(item.Reasons, "has children")
		if completed(item.State) && c.active {
			item.Warnings = append(item.Warnings, "completed parent has active children")
		} else if !completed(item.State) && !c.active {
			item.Warnings = append(item.Warnings, "all children completed, review parent status")
		}
	}
	if module.Text(r.Task["assignee"]) != "" && !r.Mine {
		item.Reasons = append(item.Reasons, "assigned to someone else")
	}
	if warning := v.Warnings[key]; warning != "" {
		item.Warnings = append(item.Warnings, warning)
	}
	if ok && l != nil {
		for _, field := range []string{"title", "description", "type", "status"} {
			if module.Text(l[field]) != module.Text(r.Task[field]) {
				item.Warnings = append(item.Warnings, "local change to "+field)
			}
		}
	}
	v.blockers(&item)
	if ok || l != nil {
		v.rank(&item)
	}
	item.Ready = len(item.Reasons) == 0
	return item
}

func validLinks(task module.Task) bool {
	switch task["depends_on"].(type) {
	case nil, []any, []string:
		return true
	default:
		return false
	}
}

func (v View) blockers(item *row) {
	seen := map[string]bool{}
	active := map[string]bool{}
	links := map[string]bool{}
	var visit func(string)
	visit = func(k string) {
		if active[k] {
			item.Reasons = append(item.Reasons, "parent cycle at "+k)
		}
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		active[k] = true
		r, ok := v.Remote[k]
		l := v.Local[k]
		if k != item.Key && !v.draft(k) && (!ok || r.Task == nil) {
			item.Reasons = append(item.Reasons, "unknown parent "+k)
		}
		if c := v.Conflicts[k]; c != "" {
			item.Reasons = append(item.Reasons, "conflict on "+k+" "+c)
		}
		_, hasDeps := l["depends_on"]
		if ok && l != nil && (parent(l) != parent(r.Task) || hasDeps && !slices.Equal(deps(l), deps(r.Task))) {
			item.Warnings = append(item.Warnings, "unconfirmed links on "+k)
		}
		for _, task := range []module.Task{r.Task, l} {
			if !validLinks(task) {
				item.Reasons = append(item.Reasons, "invalid depends_on on "+k)
			}
			for _, dep := range deps(task) {
				if links[dep] {
					continue
				}
				links[dep] = true
				item.Depends = append(item.Depends, dep)
				state := v.execution(dep)
				if state != "closed" && state != "done" || v.Conflicts[dep] != "" {
					if item.waits == nil {
						item.waits = map[int]string{}
					}
					item.waits[len(item.Reasons)] = dep
					item.Reasons = append(item.Reasons, k+" waits for "+dep+" ("+state+")")
				}
			}
			visit(parent(task))
		}
		active[k] = false
	}
	visit(item.Key)
	slices.Sort(item.Depends)
}

func (v View) rank(item *row) {
	var ranks []int
	seen := map[string]bool{}
	projects := map[string]bool{}
	known := true
	for k := item.Key; k != "" && !seen[k]; {
		seen[k] = true
		task := v.Local[k]
		if task == nil {
			task = v.Remote[k].Task
		}
		rank, err := strconv.Atoi(module.Text(task["importance"]))
		if err != nil || rank < 1 {
			item.Warnings = append(item.Warnings, "unknown importance on "+k)
			known = false
		}
		ranks = append(ranks, rank)
		memberships := task["projects"]
		if memberships == nil {
			memberships = v.Remote[k].Task["projects"]
		}
		for _, project := range module.Strings(memberships) {
			projects[project] = true
		}
		k = parent(task)
		if k == "" && len(projects) == 1 {
			for project := range projects {
				if !seen[project] {
					k = project
				}
			}
		}
	}
	item.Projects = slices.Sorted(maps.Keys(projects))
	if len(projects) > 1 {
		item.Warnings = append(item.Warnings, "ambiguous project path")
		return
	}
	if known {
		slices.Reverse(ranks)
		item.Path = ranks
	}
}

func compare(a, b row) int {
	if (a.Path == nil) != (b.Path == nil) {
		return cmp.Compare(len(b.Path), len(a.Path))
	}
	return cmp.Or(slices.Compare(a.Path, b.Path), cmp.Compare(cmp.Or(a.ID, a.Key), cmp.Or(b.ID, b.Key)))
}
