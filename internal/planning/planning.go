// Package planning evaluates a local plan against its last verified snapshot.
package planning

import (
	"cmp"
	"maps"
	"slices"
	"strconv"

	"github.com/alekzonder/oneplan/pkg/module"
)

type View struct {
	Aliases   map[string]string
	Local     map[string]module.Task
	Remote    map[string]module.Record
	Conflicts map[string]string
	Warnings  map[string]string
	Time      string
}

type row struct {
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
	boost    int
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
func (v View) assess(key string, parents map[string]bool) row {
	l := v.Local[key]
	r, ok := v.Remote[key]
	item := row{Key: key, Title: module.Text(l["title"]), State: r.State, Planning: module.Text(l["planning_status"]), Parent: parent(l)}
	if l == nil {
		item.Title = module.Text(r.Task["title"])
		item.Parent = parent(r.Task)
		item.Context = !r.Selected
	}
	if l == nil {
		item.Reasons = append(item.Reasons, "missing document")
	}
	if item.Planning != "ready" {
		item.Reasons = append(item.Reasons, "planning_status is not ready")
	}
	if !v.draft(key) && (!ok || !r.Selected) {
		item.Reasons = append(item.Reasons, "outside snapshot selection")
	}
	if v.draft(key) {
		item.State = "local"
	} else if r.State != "open" {
		item.Reasons = append(item.Reasons, "execution state is not open")
	}
	if len(r.Children) > 0 || parents[key] {
		item.Reasons = append(item.Reasons, "has children")
	}
	if module.Text(r.Task["assignee"]) != "" && !r.Mine {
		item.Reasons = append(item.Reasons, "assigned to someone else")
	}
	if warning := v.Warnings[key]; warning != "" {
		item.Warnings = append(item.Warnings, warning)
	}
	if ok && l != nil {
		for _, field := range []string{"title", "description", "type", "importance"} {
			if module.Text(l[field]) != module.Text(r.Task[field]) {
				item.Warnings = append(item.Warnings, "local change to "+field)
			}
		}
	}
	v.blockers(&item)
	if ok || v.draft(key) && l["importance"] != nil {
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
				state := v.Remote[dep].State
				if v.draft(dep) {
					state = "local"
				} else if state == "" {
					state = "unknown"
				}
				if state != "closed" || v.Conflicts[dep] != "" {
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
		task := v.Remote[k].Task
		if v.draft(k) {
			task = v.Local[k]
		}
		rank, err := strconv.Atoi(module.Text(task["importance"]))
		if err != nil || rank < 0 || rank > 110 {
			item.Warnings = append(item.Warnings, "unknown importance on "+k)
			known = false
		}
		if rank == 100 && (v.Local[k]["tracker"] != nil || v.Local[k]["planner_status"] != nil) {
			item.Warnings = append(item.Warnings, "ambiguous legacy importance 100 on "+k)
			known = false
		} else if k == item.Key && rank >= 100 && rank <= 110 {
			item.boost = rank
		}
		ranks = append(ranks, rank)
		for _, project := range module.Strings(task["projects"]) {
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
	return cmp.Or(cmp.Compare(b.boost, a.boost), slices.Compare(b.Path, a.Path), cmp.Compare(a.Key, b.Key))
}
