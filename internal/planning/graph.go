package planning

import (
	"cmp"
	"maps"
	"slices"

	"github.com/alekzonder/oneplan/pkg/module"
)

// A stage describes structural order. Readiness also depends on the snapshot.
func (v View) graph(tasks map[string]module.Task, parents map[string]children, key string) report {
	scope := map[string]module.Task{}
	items := map[string]row{}
	var include func(string) int
	include = func(k string) int {
		if item, ok := items[k]; ok {
			return item.Stage
		}
		item := v.assess(k, parents)
		// Reaching a task still being visited propagates a zero stage through the cycle.
		items[k] = item
		if tasks[k] == nil || v.Missing[k] != "" {
			return 0
		}
		scope[k] = module.Task{"depends_on": item.Depends, "parent": item.Parent}
		stage := 1
		for _, dep := range item.Depends {
			prior := include(dep)
			if prior == 0 {
				stage = 0
			} else if stage > 0 {
				stage = max(stage, prior+1)
			}
		}
		item.Stage = stage
		items[k] = item
		return stage
	}
	for _, r := range v.tree(tasks, key, false, options{depth: -1}) {
		if v.exclusion(r.Key) == "" {
			include(r.Key)
		}
	}
	result := report{Snapshot: v.Time, Cycles: Cycles(scope), Tasks: []row{}}
	for item := range maps.Values(items) {
		result.Tasks = append(result.Tasks, item)
	}
	slices.SortFunc(result.Tasks, func(a, b row) int {
		if a.Stage == 0 && b.Stage != 0 {
			return 1
		}
		if b.Stage == 0 && a.Stage != 0 {
			return -1
		}
		return cmp.Or(cmp.Compare(a.Stage, b.Stage), compare(a, b))
	})
	return result
}
