package workspace

import (
	"cmp"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alekzonder/oneplan/internal/planning"
)

var slugFormat = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")

func (w *Workspace) closed(k string) bool {
	d := w.Docs[k]
	if text(d.Task["key"]) != "" {
		switch w.Records[k].State {
		case "closed", "cancelled":
			return true
		case "", "unknown":
			return strings.HasPrefix(d.Path, "completed/")
		}
		return false
	}
	return d.Task["status"] == "done" || d.Task["status"] == "cancelled"
}
func (w *Workspace) group(k string) string {
	return w.groupFor(k, w.Docs[k].Task)
}
func (w *Workspace) byPosition(a, b string) int {
	x, y := w.Docs[a], w.Docs[b]
	if rank(x) == 0 && rank(y) > 0 {
		return 1
	}
	if rank(y) == 0 && rank(x) > 0 {
		return -1
	}
	if rank(x) == 0 && (projectRecord(a) || projectRecord(b)) {
		if projectRecord(a) != projectRecord(b) {
			if projectRecord(a) {
				return 1
			}
			return -1
		}
		return cmp.Compare(a, b)
	}
	return cmp.Or(cmp.Compare(rank(x), rank(y)), cmp.Compare(text(x.Task["id"]), text(y.Task["id"])))
}
func previous(d *Document) int {
	p := d.Path
	if containerFile(p) {
		p = filepath.Dir(p)
	}
	prefix, _, _ := strings.Cut(filepath.Base(p), "-")
	n, _ := strconv.Atoi(prefix)
	return n
}
func (w *Workspace) prepare(k string, now time.Time) error {
	d := w.Docs[k]
	t := d.Task
	if err := validateProject(k, t); err != nil {
		return err
	}
	title := strings.TrimSpace(text(t["title"]))
	if title == "" {
		return fmt.Errorf("missing title")
	}
	if t["slug"] == nil {
		t["slug"] = normalizeSlug(title)
		if projectRecord(k) && t["slug"] == "" {
			t["slug"] = normalizeSlug(k)
		}
	}
	if !slugFormat.MatchString(text(t["slug"])) || len(text(t["slug"])) > 160 {
		return fmt.Errorf("provide a short kebab-case slug with --slug")
	}
	if t["type"] == nil {
		t["type"] = "task"
	}
	if !slugFormat.MatchString(text(t["type"])) {
		return fmt.Errorf("invalid type")
	}
	if t["importance"] != nil && rank(d) < 1 {
		return fmt.Errorf("importance must be a positive integer")
	}
	if text(t["key"]) == "" {
		if t["status"] == nil {
			t["status"] = "open"
		}
		switch t["status"] {
		case "open", "done", "in_progress", "cancelled":
		default:
			return fmt.Errorf("invalid local status")
		}
	} else if r, ok := w.Records[k]; ok && !equal(t["status"], r.Task["status"]) {
		w.issues[k] = "status is managed externally"
	}
	if t["planning_status"] == nil && !projectRecord(k) {
		t["planning_status"] = "draft"
	}
	if t["type"] == "project" || t["as_project"] == true {
		w.expanded[k] = true
	}
	if w.closed(k) {
		return w.completeTime(k, now)
	}
	if strings.HasPrefix(d.Path, "completed/") {
		delete(t, "importance")
	}
	delete(t, "completed_at")
	return nil
}
func (w *Workspace) completeTime(k string, now time.Time) error {
	t := w.Docs[k].Task
	stamp := text(t["completed_at"])
	if v, ok := t["completed_at"].(time.Time); ok {
		stamp = v.Format(time.RFC3339Nano)
	}
	if remote := w.Records[k].CompletedAt; remote != "" {
		stamp = remote
	}
	if stamp != "" {
		v, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return fmt.Errorf("invalid completed_at %q", stamp)
		}
		now = v
	}
	t["completed_at"] = now.UTC().Format("2006-01-02T15:04:05.000000000Z")
	return nil
}

func (w *Workspace) validateTree() error {
	tasks := map[string]Task{}
	for k, r := range w.Records {
		tasks[k] = r.Task
	}
	now := time.Now()
	for _, k := range keys(w.Docs) {
		if err := w.prepare(k, now); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		t := w.normalized(w.Docs[k])
		tasks[k] = t
		p := text(t["parent"])
		if p != "" {
			if !validReference(p) {
				return fmt.Errorf("%s: parent must be an ID or key", k)
			}
			if reason := w.Missing[p]; reason != "" {
				w.issues[k] = "parent " + p + " unavailable: " + reason
			} else if parent := w.Docs[p]; parent != nil {
				w.expanded[p] = true
				if w.closed(p) && !w.closed(k) {
					if parent.Task["key"] == nil {
						return fmt.Errorf("active %s has completed parent %s; reopen parent first", k, p)
					}
					w.issues[k] = "external parent is closed"
				}
			} else if w.Records[p].Task != nil {
				w.issues[k] = "parent is outside local selection"
			} else {
				return fmt.Errorf("%s: unknown parent %s", k, p)
			}
		}
		for _, ref := range list(t["depends_on"]) {
			if !validReference(ref) {
				return fmt.Errorf("%s: expected dependency ID or key", k)
			}
			if w.Docs[ref] == nil && w.Records[ref].Task == nil && w.Missing[ref] == "" {
				return fmt.Errorf("%s: unknown dependency %s", k, ref)
			}
		}
	}
	if cycles := planning.Cycles(tasks); len(cycles) > 0 {
		return fmt.Errorf("cycle: %v", cycles[0])
	}
	return nil
}

// Insert edited ranks before the old occupants, keeping other siblings in order.
func (w *Workspace) order(group []string) error {
	var moves, rest []string
	explicit := false
	for _, k := range group {
		d := w.Docs[k]
		n := rank(d)
		changed := w.explicit[k] || n > 0 && (previous(d) > 0 || projectRecord(k)) && previous(d) != n
		if changed && d.original != nil && !projectRecord(k) {
			explicit = true
		}
		if n > 0 && (changed || k == w.created) {
			moves = append(moves, k)
		} else {
			rest = append(rest, k)
		}
	}
	slices.SortFunc(rest, w.byPosition)
	slices.SortFunc(moves, func(a, b string) int {
		return cmp.Or(cmp.Compare(rank(w.Docs[a]), rank(w.Docs[b])), cmp.Compare(previous(w.Docs[a]), previous(w.Docs[b])), w.byPosition(a, b))
	})
	for i := range group {
		if len(rest) == 0 || len(moves) > 0 && rank(w.Docs[moves[0]]) <= i+1 {
			group[i], moves = moves[0], moves[1:]
		} else {
			group[i], rest = rest[0], rest[1:]
		}
	}
	return w.syncOrder(group, explicit)
}

type siblings struct{ parent, year string }

func (w *Workspace) projectMove(group []string) bool {
	for _, k := range group {
		if w.explicit[k] || projectRecord(k) && rank(w.Docs[k]) > 0 && rank(w.Docs[k]) != previous(w.Docs[k]) {
			return true
		}
	}
	return false
}

func (w *Workspace) number() (map[string]string, error) {
	groups := map[siblings][]string{}
	for k, d := range w.Docs {
		if w.personal(k) {
			continue
		}
		g := siblings{parent: w.group(k)}
		if w.closed(k) {
			g.year = text(d.Task["completed_at"])[:4]
		}
		groups[g] = append(groups[g], k)
	}
	numbers := map[string]string{}
	for g, group := range groups {
		if g.year == "" {
			if err := w.order(group); err != nil {
				return nil, err
			}
		} else {
			slices.SortFunc(group, func(a, b string) int {
				x, y := w.Docs[a].Task, w.Docs[b].Task
				return cmp.Or(cmp.Compare(text(x["completed_at"]), text(y["completed_at"])), cmp.Compare(text(x["id"]), text(y["id"])))
			})
		}
		assignProjects := g.parent == "projects" && w.projectMove(group)
		width := max(4, len(strconv.Itoa(len(group))))
		for i, k := range group {
			if projectRecord(k) && rank(w.Docs[k]) == 0 && !assignProjects {
				numbers[k] = ""
				continue
			}
			w.Docs[k].Task["importance"] = i + 1
			numbers[k] = fmt.Sprintf("%0*d-", width, i+1)
		}
	}
	return numbers, nil
}
func (w *Workspace) target(k string, numbers map[string]string) string {
	d := w.Docs[k]
	if w.personal(k) {
		return d.Path
	}
	year := ""
	if w.closed(k) {
		year = text(d.Task["completed_at"])[:4]
	}
	parts := []string{}
	if w.expanded[k] {
		parts = append(parts, "0000-"+text(d.Task["type"])+".md")
	}
	for {
		t := w.Docs[k].Task
		name := text(t["slug"]) + "-" + text(t["id"])
		if !w.expanded[k] {
			name += ".md"
		}
		if year == "" && !w.closed(k) || year != "" && !w.expanded[k] {
			name = numbers[k] + name
		}
		parts = append(parts, name)
		p := w.layoutParent(k)
		if year == "" && w.Missing[p] != "" && !projectRecord(p) {
			segment := url.PathEscape(p)
			if strings.EqualFold(segment, "docs") {
				segment = "%64" + segment[1:]
			}
			parts = append(parts, segment, "unresolved")
			break
		}
		if p == "" || w.Docs[p] == nil {
			if w.group(k) == "projects" && p == "" {
				parts = append(parts, "projects")
			} else {
				parts = append(parts, "tasks")
			}
			break
		}
		k = p
	}
	if year != "" {
		parts = append(parts, year, "completed")
	}
	slices.Reverse(parts)
	return filepath.Join(parts...)
}

func (w *Workspace) Organize(dry bool) error {
	if err := w.validateTree(); err != nil {
		return err
	}
	numbers, err := w.number()
	if err != nil {
		return err
	}
	paths := map[string]string{}
	if dry {
		w.preview = map[string]string{}
	}
	for _, k := range keys(w.Docs) {
		d := w.Docs[k]
		to := w.target(k, numbers)
		paths[k] = to
		if d.Path == to && !w.dirty(d) {
			continue
		}
		if dry {
			w.preview[k] = to
			w.Log = append(w.Log, fmt.Sprintf("%s  %s -> %s", k, d.Path, to))
		} else if w.human {
			w.Log = append(w.Log, w.label(k)+"\n  "+to)
		} else {
			w.Log = append(w.Log, text(d.Task["id"])+"  "+to)
		}
	}
	if dry {
		return w.validateLayout(paths)
	}
	if err = w.applyLayout(paths); err != nil {
		return err
	}
	for k, e := range w.Entries {
		if d := w.Docs[k]; d != nil {
			w.remember(d, e)
		}
	}
	clear(w.explicit)
	return w.persist()
}
