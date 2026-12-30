package planning

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/alekzonder/oneplan/pkg/module"
)

func projectKey(t module.Task) string {
	p, _ := module.Projects(t["projects"])
	if p == 0 {
		return ""
	}
	return "project:" + strconv.Itoa(p)
}

// Rank the complete snapshot before restricting candidates to a project.
func (v View) externalPositions(tasks map[string]module.Task) map[string]int {
	primary := map[string]bool{}
	for _, task := range tasks {
		if parent(task) == "" {
			primary[projectKey(task)] = true
		}
	}
	groups := map[string][]string{}
	scores := map[string]int{}
	ids := map[string]string{}
	for k, r := range v.Remote {
		p := cmp.Or(parent(r.Task), projectKey(r.Task))
		if strings.HasPrefix(k, "project:") {
			if !primary[k] {
				continue
			}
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

func (v View) rank(item *row) {
	seen := map[string]bool{}
	ancestors := map[int]bool{}
	for k := item.Key; k != "" && !seen[k]; {
		seen[k] = true
		task := v.task(k)
		n, err := strconv.Atoi(module.Text(task["importance"]))
		if v.published() || v.Local[k] == nil {
			n = v.positions[k]
		}
		if err != nil || n < 1 {
			item.Warnings = append(item.Warnings, "unknown importance on "+k)
		}
		item.Path = append(item.Path, n)
		primary, secondary := module.Projects(task["projects"])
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
		k = cmp.Or(parent(task), projectKey(task))
	}
	item.AncestorProjects = []int{}
	for id := range ancestors {
		item.AncestorProjects = append(item.AncestorProjects, id)
	}
	slices.Sort(item.AncestorProjects)
	slices.Reverse(item.Path)
	if slices.ContainsFunc(item.Path, func(n int) bool { return n < 1 }) {
		item.Path = nil
	}
}
