package skills

import (
	_ "embed"
	"strings"
)

//go:embed oneplan/SKILL.md
var oneplan string

// Guide returns the OnePlan skill without its YAML front matter.
func Guide() string {
	_, body, _ := strings.Cut(oneplan, "\n---\n")
	return strings.TrimPrefix(body, "\n")
}
