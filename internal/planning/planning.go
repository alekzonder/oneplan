// Package planning evaluates a local plan against its last verified snapshot.
package planning

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/alekzonder/oneplan/pkg/module"
)

type Change struct{ From, To string }

type OrderRow struct {
	Position int    `json:"position"`
	Key      string `json:"key"`
	Value    any    `json:"value"`
}

type OrderDiagnostic struct {
	Group   string     `json:"group"`
	Kind    string     `json:"kind"`
	Keys    []string   `json:"keys"`
	Local   []OrderRow `json:"local"`
	Message string     `json:"message"`
	Pending bool       `json:"pending"`
}

type View struct {
	OrderDiagnostics []OrderDiagnostic
	Config           Config
	Missing          map[string]string
	Order            *module.Order
	positions        map[string]int
	branches         map[string]bool
	Layout           map[string]Change
	Aliases          map[string]string
	Local            map[string]module.Task
	Remote           map[string]module.Record
	Conflicts        map[string]string
	Warnings         map[string]string
	Time             string
}

type projectRef struct {
	Status     any    `json:"status"`
	ID         string `json:"id,omitempty"`
	Key        string `json:"key,omitempty"`
	Title      string `json:"title"`
	Importance *int   `json:"importance"`
}

type row struct {
	Status          any         `json:"status"`
	StatusStartTime any         `json:"status_start_time"`
	Importance      *int        `json:"importance"`
	WorkingProject  *projectRef `json:"working_project"`
	Standalone      bool        `json:"standalone"`

	draft            bool
	waits            map[int]string
	issues           []string
	ID               string         `json:"id"`
	Key              string         `json:"key"`
	Title            string         `json:"title"`
	State            string         `json:"state,omitempty"`
	Planning         string         `json:"planning_status,omitempty"`
	Context          bool           `json:"context,omitempty"`
	Ready            bool           `json:"ready"`
	Path             []int          `json:"path"`
	Projects         map[string]any `json:"projects,omitempty"`
	AncestorProjects []int          `json:"ancestor_projects"`
	Reasons          []string       `json:"reasons"`
	Warnings         []string       `json:"warnings,omitempty"`
	Depends          []string       `json:"depends_on,omitempty"`
	Parent           string         `json:"parent,omitempty"`
	Depth            int            `json:"depth,omitempty"`
	Stage            int            `json:"stage,omitempty"`
	Task             module.Task    `json:"task,omitempty"`
}

func (r row) MarshalJSON() ([]byte, error) {
	type fields row
	var id, key *string
	if r.ID != "" {
		id = &r.ID
	}
	if !r.draft {
		key = &r.Key
	}
	var path []*int
	for i, n := range r.Path {
		if n > 0 {
			path = append(path, &r.Path[i])
		} else {
			path = append(path, nil)
		}
	}
	return json.Marshal(struct {
		Path []*int `json:"path"`
		fields
		ID  *string `json:"id"`
		Key *string `json:"key"`
	}{path, fields(r), id, key})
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
	if v.Missing[k] != "" {
		return "unknown"
	}
	if v.draft(k) && !v.published() {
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
	if v.published() {
		return out
	}
	for k, t := range v.Local {
		add(parent(t), k)
	}
	return out
}

func (v View) describe(key string) row {
	l := v.Local[key]
	r := v.Remote[key]
	task := v.task(key)
	item := row{ID: module.Text(l["id"]), Key: key, draft: v.draft(key), Title: module.Text(task["title"]), State: v.execution(key), Planning: module.Text(l["planning_status"]), Parent: parent(task)}
	item.Reasons = []string{}
	item.Status, item.StatusStartTime = r.Task["status"], r.Task["status_start_time"]
	if item.draft && !v.published() {
		item.Status = l["status"]
	}
	if task == nil {
		item.Title = module.Text(l["title"])
	}
	if strings.HasPrefix(key, "project:") {
		item.Context = true
		item.Reasons = []string{"project metadata"}
	}
	return item
}

func (v View) assess(key string, parents map[string]children) row {
	l := v.Local[key]
	r, ok := v.Remote[key]
	item := v.describe(key)
	if item.Context {
		v.rank(&item)
		return item
	}
	if reason := v.exclusion(key); reason != "" {
		item.Context = true
		item.Reasons = append(item.Reasons, reason)
	} else if l == nil {
		item.Context = true
		item.Reasons = append(item.Reasons, "missing document")
	} else if !item.draft && !r.Selected && !r.Descendant {
		item.Reasons = append(item.Reasons, "outside snapshot selection")
	}
	if item.Planning != "ready" {
		item.Reasons = append(item.Reasons, "planning_status is not ready")
	}
	for _, child := range r.Children {
		item.unavailable(v.Missing, "child", child)
	}
	if item.State == "paused" {
		item.Reasons = append(item.Reasons, "Status is paused ("+cmp.Or(module.Text(r.Task["status"]), "paused")+")")
	} else if item.State != "open" {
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

func (item *row) unavailable(missing map[string]string, role, key string) bool {
	if reason := missing[key]; reason != "" {
		msg := "unavailable " + role + " " + key + " (" + reason + ")"
		item.Reasons = append(item.Reasons, msg)
		item.issues = append(item.issues, msg)
		return true
	}
	return false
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
		role := "parent"
		if k == item.Key {
			role = "task"
		}
		if item.unavailable(v.Missing, role, k) {
			active[k] = false
			return
		}
		if v.published() {
			l = nil
		}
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
				v.dependency(item, k, dep)
			}
			visit(parent(task))
		}
		active[k] = false
	}
	visit(item.Key)
	slices.Sort(item.Depends)
}

func (v View) dependency(item *row, k, dep string) {
	if item.unavailable(v.Missing, "dependency", dep) {
		return
	}
	state := v.execution(dep)
	if state != "closed" && state != "done" || v.Conflicts[dep] != "" {
		if item.waits == nil {
			item.waits = map[int]string{}
		}
		item.waits[len(item.Reasons)] = dep
		item.Reasons = append(item.Reasons, k+" waits for "+dep+" ("+state+")")
	}
}

func compare(a, b row) int {
	if (a.Path == nil) != (b.Path == nil) {
		return cmp.Compare(len(b.Path), len(a.Path))
	}
	if len(a.Path) > 0 && (a.Path[0] == 0 || b.Path[0] == 0) {
		if a.Path[0] != b.Path[0] {
			return cmp.Compare(b.Path[0], a.Path[0])
		}
		if diff := cmp.Compare(a.WorkingProject.Key, b.WorkingProject.Key); diff != 0 {
			return diff
		}
	}
	return cmp.Or(slices.Compare(a.Path, b.Path), cmp.Compare(cmp.Or(a.ID, a.Key), cmp.Or(b.ID, b.Key)))
}
