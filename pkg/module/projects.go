package module

import (
	"fmt"
	"slices"
)

// ProjectRoles returns the canonical role map. Zero means no primary project.
func ProjectRoles(primary int, secondary []int) map[string]any {
	var p any
	if primary != 0 {
		p = primary
	}
	return map[string]any{"primary": p, "secondary": sortedProjects(primary, append([]int{}, secondary...))}
}

func sortedProjects(primary int, ids []int) []int {
	slices.Sort(ids)
	return slices.DeleteFunc(slices.Compact(ids), func(id int) bool { return id == primary })
}

// Projects reads previously validated roles from Markdown or a JSON snapshot.
func Projects(value any) (int, []int) {
	p, s, _ := ParseProjects(value)
	return p, s
}

func projectID(value any) int {
	switch n := value.(type) {
	case int:
		return n
	case float64:
		if float64(int(n)) == n {
			return int(n)
		}
	}
	return 0
}

// ParseProjects validates a complete role map and treats secondary IDs as a set.
func ParseProjects(value any) (int, []int, error) {
	roles, _ := value.(map[string]any)
	if task, ok := value.(Task); ok {
		roles = task
	}
	primary, ok := roles["primary"]
	p := projectID(primary)
	if !ok || len(roles) != 2 || (primary != nil && p <= 0) {
		return 0, nil, fmt.Errorf("invalid project roles")
	}
	ids := []int{}
	switch list := roles["secondary"].(type) {
	case []int:
		ids = append(ids, list...)
	case []any:
		for _, id := range list {
			ids = append(ids, projectID(id))
		}
	default:
		return 0, nil, fmt.Errorf("expected secondary project list")
	}
	for _, id := range ids {
		if id <= 0 {
			return 0, nil, fmt.Errorf("invalid secondary project number")
		}
	}
	return p, sortedProjects(p, ids), nil
}
