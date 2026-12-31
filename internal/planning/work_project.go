package planning

import (
	"strconv"

	"github.com/alekzonder/oneplan/pkg/module"
)

// WorkProject is a grouping decision only. Never rewrite the stored roles.
func WorkProject(t module.Task, personal int) string {
	primary, secondary := module.Projects(t["projects"])
	if primary == 0 {
		return ""
	}
	if primary == personal {
		if len(secondary) != 1 {
			return ""
		}
		primary = secondary[0]
	}
	return "project:" + strconv.Itoa(primary)
}
