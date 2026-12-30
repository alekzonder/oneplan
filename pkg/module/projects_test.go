package module

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestProjectRoles(t *testing.T) {
	empty, _ := json.Marshal(ProjectRoles(0, nil))
	if string(empty) != `{"primary":null,"secondary":[]}` {
		t.Fatal(string(empty))
	}
	want := ProjectRoles(10, []int{42, 10, 20, 42})
	data, _ := json.Marshal(want)
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{want, Task(want), decoded, map[string]any{"primary": 10, "secondary": []any{20, 42}}} {
		p, s := Projects(value)
		if p != 10 || !slices.Equal(s, []int{20, 42}) {
			t.Fatal(p, s)
		}
	}
	for _, value := range []any{nil, []any{1}, map[string]any{"primary": 1.5, "secondary": []int{}}, map[string]any{"primary": 1, "secondary": []any{"42"}}} {
		if _, _, err := ParseProjects(value); err == nil {
			t.Fatal(value)
		}
	}
}
