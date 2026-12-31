package planning

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/alekzonder/oneplan/pkg/module"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type Config struct {
	PersonalProject int  `yaml:"personal_project,omitempty"`
	PublishedOnly   bool `yaml:"published_only,omitempty"`
	Project         int  `yaml:"project,omitempty"`
}

func ParseProject(s string) (int, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(s, "project:"), 10, strconv.IntSize-1)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("invalid project %q: expected a positive number or project:<number>", s)
	}
	return int(n), nil
}

func (c *Config) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("planning must be a mapping")
	}
	for i := 0; i < len(node.Content); i += 2 {
		k, v := node.Content[i].Value, node.Content[i+1]
		switch k {
		case "published_only":
			if err := v.Decode(&c.PublishedOnly); err != nil {
				return err
			}
		case "project", "personal_project":
			id, err := ParseProject(v.Value)
			if err != nil {
				return err
			}
			if k == "project" {
				c.Project = id
			} else {
				c.PersonalProject = id
			}
		default:
			return fmt.Errorf("unknown planning option %q", k)
		}
	}
	return nil
}

func (v *View) mode(cmd *cobra.Command) error {
	f := cmd.Flags()
	if f.Lookup("published") == nil {
		v.Config = Config{PersonalProject: v.Config.PersonalProject}
		return nil
	}
	all, _ := f.GetBool("all")
	published, _ := f.GetBool("published")
	if (all && cmd.Name() != "list") || published || f.Changed("project") {
		v.Config = Config{PublishedOnly: published, PersonalProject: v.Config.PersonalProject}
	}
	if f.Changed("project") {
		s, _ := f.GetString("project")
		n, err := ParseProject(s)
		if err != nil {
			return err
		}
		v.Config.Project = n
	}
	if v.published() && v.Time == "" {
		return fmt.Errorf("published planning needs a snapshot: run oneplan pull")
	}
	return nil
}

func (v View) published() bool { return v.Config.PublishedOnly || v.Config.Project != 0 }

func (v View) task(k string) module.Task {
	if !v.published() && v.Local[k] != nil {
		return v.Local[k]
	}
	return v.Remote[k].Task
}

func (v View) exclusion(k string) string {
	if !v.published() {
		return ""
	}
	if v.draft(k) {
		return "unpublished draft"
	}
	r := v.Remote[k]
	if r.Task == nil || !r.Selected && !r.Descendant {
		return "outside snapshot selection"
	}
	if v.Local[k] == nil {
		return "missing document"
	}
	p, s := module.Projects(r.Task["projects"])
	if id := v.Config.Project; id != 0 && p != id && !slices.Contains(s, id) {
		return fmt.Sprintf("outside project %d", id)
	}
	return ""
}
