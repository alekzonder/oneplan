package planning

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/alekzonder/oneplan/pkg/module"
)

func (v View) projectRoot(k string) bool {
	l := v.Local[k]
	return strings.HasPrefix(k, "project:") || l["as_project"] == true || l["type"] == "project"
}

func (v View) branchParent(k string, task module.Task) string {
	if p := parent(task); p != "" || v.projectRoot(k) {
		return p
	}
	return WorkProject(task, v.Config.PersonalProject)
}

// Only roots of local or selected branches can introduce a working project.
func (v View) rankedBranches(tasks map[string]module.Task) map[string]bool {
	seen := map[string]bool{}
	for k := range tasks {
		r := v.Remote[k]
		if strings.HasPrefix(k, "project:") || !r.Selected && !r.Descendant && (v.published() || v.Local[k] == nil) {
			continue
		}
		for k != "" && !seen[k] {
			seen[k] = true
			k = v.branchParent(k, tasks[k])
		}
	}
	return seen
}

// Rank the complete snapshot before restricting candidates to a project.
func (v View) externalPositions() map[string]int {
	groups := map[string][]string{}
	scores := map[string]int{}
	ids := map[string]string{}
	for k, r := range v.Remote {
		p := v.branchParent(k, r.Task)
		if !v.branches[k] || p == "" && v.Local[k]["as_project"] == true {
			continue
		}
		if strings.HasPrefix(k, "project:") {
			p = "projects"
		}
		groups[p] = append(groups[p], k)
		if n, err := strconv.Atoi(module.Text(r.Task["importance"])); err == nil {
			scores[k] = n
		}
		ids[k] = cmp.Or(module.Text(v.Local[k]["id"]), k)
	}
	positions := map[string]int{}
	for _, keys := range groups {
		slices.SortFunc(keys, func(a, b string) int {
			x, okX := scores[a]
			y, okY := scores[b]
			if okX != okY {
				if okX {
					return -1
				}
				return 1
			}
			diff := cmp.Compare(x, y)
			if v.Order != nil && v.Order.Descending {
				diff = -diff
			}
			return cmp.Or(diff, cmp.Compare(ids[a], ids[b]), cmp.Compare(a, b))
		})
		for i, k := range keys {
			positions[k] = i + 1
		}
	}
	return positions
}

func (v View) position(k string) (int, bool) {
	task := v.task(k)
	local := v.Local[k] != nil && (!v.published() || v.projectRoot(k) && parent(task) == "")
	if local {
		task = v.Local[k]
	}
	n, err := strconv.Atoi(module.Text(task["importance"]))
	if local {
		return n, err == nil && n > 0
	}
	if strings.HasPrefix(k, "project:") && err != nil {
		return 0, false
	}
	return v.positions[k], err == nil && v.positions[k] > 0
}

func (v View) rank(item *row) {
	seen := map[string]bool{}
	ancestors := map[int]bool{}
	item.Standalone = true
	for k := item.Key; k != "" && !seen[k]; {
		seen[k] = true
		task := v.task(k)
		n, known := v.position(k)
		if !known && !strings.HasPrefix(k, "project:") {
			item.Warnings = append(item.Warnings, "unknown importance on "+k)
		}
		item.Path = append(item.Path, n)
		if k == item.Key && known {
			item.Importance = &n
		}
		if parent(task) == "" && v.projectRoot(k) {
			ref := &projectRef{Status: v.Remote[k].Task["status"], ID: module.Text(v.Local[k]["id"]), Title: cmp.Or(module.Text(task["title"]), module.Text(v.Local[k]["title"]))}
			if v.draft(k) {
				ref.Status = task["status"]
			} else {
				ref.Key = k
			}
			if known {
				ref.Importance = &n
			}
			item.WorkingProject = ref
			item.Standalone = false
		}
		primary, secondary := module.Projects(task["projects"])
		if id := v.Config.PersonalProject; id != 0 {
			if primary == id {
				primary = 0
			}
			secondary = slices.DeleteFunc(secondary, func(n int) bool { return n == id })
		}
		if k == item.Key {
			item.Projects = module.ProjectRoles(primary, secondary)
		} else {
			if primary != 0 {
				ancestors[primary] = true
			}
			for _, id := range secondary {
				ancestors[id] = true
			}
		}
		k = v.branchParent(k, task)
	}
	item.AncestorProjects = slices.Sorted(maps.Keys(ancestors))
	if item.AncestorProjects == nil {
		item.AncestorProjects = []int{}
	}
	slices.Reverse(item.Path)
	start := 0
	if item.WorkingProject != nil && item.WorkingProject.Importance == nil {
		start = 1
	}
	if slices.ContainsFunc(item.Path[start:], func(n int) bool { return n < 1 }) {
		item.Path = nil
	}
}
