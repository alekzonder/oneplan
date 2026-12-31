package workspace

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/alekzonder/oneplan/internal/planning"
	"github.com/alekzonder/oneplan/pkg/module"
)

var ErrDrift = errors.New("plan changed; review the refreshed diff")

type Batch struct {
	OrderDiagnostics []planning.OrderDiagnostic
	Scope
	Jobs     map[string]Task
	Added    map[string]bool
	Problems []string
	watch    map[string]bool
	rejected map[string]string
	linked   map[string][]string
}

func (b *Batch) problem(k string, err error) {
	b.Problems = append(b.Problems, k+": "+err.Error())
}

func (w *Workspace) checkProjectEdit(k string) error {
	d := w.Docs[k]
	desired, ok := d.Task["projects"]
	if !ok || equal(desired, w.Entries[k].Base["projects"]) {
		return nil
	}
	r := w.Records[k]
	old, _, err := module.ParseProjects(r.Task["projects"])
	if err != nil || w.Fields["projects"] != "bidirectional" {
		return fmt.Errorf("cannot safely update projects: membership unavailable or read-only")
	}
	next, _, err := module.ParseProjects(desired)
	if err != nil {
		return err
	}
	if old != next && len(r.Children) > 0 {
		return fmt.Errorf("%w: cannot safely change primary project with children", module.ErrRejected)
	}
	return nil
}

func (w *Workspace) checkLinks(k string, changes Task) error {
	before := w.Records[k].Task
	if _, changed := changes["parent"]; changed && w.Missing[text(before["parent"])] != "" {
		return fmt.Errorf("cannot change unavailable parent %s", before["parent"])
	}
	if _, changed := changes["depends_on"]; changed {
		for _, ref := range list(before["depends_on"]) {
			if w.Missing[ref] != "" && !slices.Contains(list(changes["depends_on"]), ref) {
				return fmt.Errorf("cannot remove unavailable dependency %s", ref)
			}
		}
	}
	return w.checkRefs(changes)
}

func (w *Workspace) Prepare(c Caller, s Scope) Batch {
	b := Batch{Scope: s, rejected: map[string]string{}, linked: map[string][]string{}, watch: maps.Clone(s.Selected), Jobs: map[string]Task{}, Added: map[string]bool{}}
	graph := map[string]Task{}
	for k, r := range w.Records {
		graph[k] = maps.Clone(r.Task)
	}
	for _, k := range keys(s.Selected) {
		d := w.Docs[k]
		if projectRecord(k) || text(d.Task["key"]) == "" {
			continue
		}
		changes := w.changes(k)
		delete(changes, "importance")
		if e := w.Entries[k]; e != nil && len(e.Conflicts) > 0 {
			continue
		}
		if err := w.preflight(k); err != nil {
			if w.Missing[k] == "" || len(changes) > 0 {
				b.problem(k, err)
			}
			continue
		}
		if err := w.checkProjectEdit(k); errors.Is(err, module.ErrRejected) {
			b.rejected[k] = err.Error()
		} else if err != nil {
			b.problem(k, err)
		}
		if len(changes) == 0 {
			continue
		}
		if err := w.checkLinks(k, changes); err != nil {
			b.problem(k, err)
			continue
		}
		// Keep old edges until every addition has been verified.
		extra := slices.Clone(list(changes["depends_on"]))
		if p := text(changes["parent"]); p != "" {
			extra = append(extra, p)
		}
		graph[k]["depends_on"] = edges(nil, extra, list(graph[k]["depends_on"]))
		b.Jobs[k] = changes
	}
	for _, cycle := range planning.Cycles(graph) {
		for _, k := range cycle {
			if b.Jobs[k] != nil {
				b.problem(k, fmt.Errorf("intermediate cycle %v", cycle))
				break
			}
		}
	}
	w.checkTransfers(&b)
	w.expandOrders(&b)
	w.validateJobs(c, &b)
	return b
}

func (w *Workspace) validateJobs(c Caller, b *Batch) {
	first := map[string]string{}
	for k, job := range b.Jobs {
		if job["importance"] != nil {
			parent := w.group(k)
			if other := first[parent]; other != "" {
				b.link(k, other)
			}
			first[parent] = k
		}
	}
	for _, k := range keys(b.rejected) {
		b.reject(k, b.rejected[k], nil)
	}
	if c != nil && len(b.Problems) == 0 {
		for _, op := range w.operations(*b) {
			if b.rejected[op.key] != "" {
				continue
			}
			if _, err := c.Call("validate", w.request(op.key, op.changes)); errors.Is(err, module.ErrRejected) {
				b.reject(op.key, err.Error(), nil)
			} else if err != nil {
				b.problem(op.key, err)
			}
		}
	}
}

func (w *Workspace) checkTransfers(b *Batch) {
	pending := map[string][]string{}
	removed := map[string][]string{}
	for _, k := range keys(b.Jobs) {
		if deps, ok := b.Jobs[k]["depends_on"]; ok {
			for _, ref := range list(w.Records[k].Task["depends_on"]) {
				if !slices.Contains(list(deps), ref) {
					removed[ref] = append(removed[ref], k)
				}
			}
		}
	}
	if len(removed) == 0 {
		return
	}
	for _, k := range keys(w.Docs) {
		d := w.Docs[k]
		if text(d.Task["key"]) == "" {
			continue
		}
		for _, ref := range list(w.normalized(d)["depends_on"]) {
			if len(removed[ref]) == 0 {
				continue
			}
			b.watch[k] = true
			if !slices.Contains(list(w.Records[k].Task["depends_on"]), ref) {
				if _, selected := b.Jobs[k]["depends_on"]; selected {
					for _, from := range removed[ref] {
						b.link(k, from)
					}
				} else {
					pending[ref] = append(pending[ref], k)
				}
			}
		}
	}
	for _, ref := range keys(pending) {
		for _, k := range removed[ref] {
			b.problem(k, fmt.Errorf("incomplete transfer of %s; use oneplan push %s %s", ref, k, strings.Join(pending[ref], " ")))
		}
	}
}

type operation struct {
	key     string
	changes Task
}

func (w *Workspace) operations(b Batch) []operation {
	var writes, removals []operation
	for _, k := range keys(b.Jobs) {
		changes := maps.Clone(b.Jobs[k])
		deps, changed := changes["depends_on"]
		delete(changes, "depends_on")
		if len(changes) > 0 {
			writes = append(writes, operation{k, changes})
		}
		if !changed {
			continue
		}
		current := list(w.Records[k].Task["depends_on"])
		union := edges(nil, current, list(deps))
		if !slices.Equal(union, sorted(current)) {
			writes = append(writes, operation{k, Task{"depends_on": union}})
		}
		if !slices.Equal(union, sorted(list(deps))) {
			removals = append(removals, operation{k, Task{"depends_on": deps}})
		}
	}
	return append(writes, removals...)
}

func (w *Workspace) recheck(c Caller, b Batch) error {
	known := w.knownKeys()
	fresh, err := c.Call("pull", module.Request{Keys: keys(known)})
	if err != nil {
		return err
	}
	if fresh.Partial || fresh.Records == nil {
		return fmt.Errorf("incomplete snapshot")
	}
	for k := range known {
		if fresh.Records[k].Task == nil && fresh.Missing[k] == "" {
			return fmt.Errorf("incomplete snapshot: missing %s", k)
		}
	}
	if b.all {
		if maps.Equal(w.Missing, fresh.Missing) && equal(w.Records, fresh.Records) {
			return nil
		}
		return ErrDrift
	}
	if b.tree != "" {
		next := *w
		next.Records, next.Missing = fresh.Records, fresh.Missing
		scope, err := next.Scope(nil, b.tree, true)
		if err != nil || !maps.Equal(b.branch, scope.branch) || !maps.Equal(b.Skipped, scope.Skipped) {
			return ErrDrift
		}
	}
	return w.checkRecords(b, fresh)
}

func (w *Workspace) checkRecords(b Batch, fresh module.Response) error {
	watch := maps.Clone(b.watch)
	maps.Copy(watch, b.branch)
	maps.Copy(watch, b.Added)
	groups := map[string]bool{}
	for k, changes := range b.Jobs {
		if changes["importance"] != nil {
			groups[w.group(k)] = true
		}
		if parent := text(changes["parent"]); parent != "" {
			watch[parent] = true
		}
		for _, ref := range list(changes["depends_on"]) {
			watch[ref] = true
		}
	}
	for g := range groups {
		if !equal(w.members(w.Records, g), w.members(fresh.Records, g)) {
			return ErrDrift
		}
	}
	queue := keys(watch)
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		if w.Missing[k] != fresh.Missing[k] || !equal(w.Records[k], fresh.Records[k]) {
			return ErrDrift
		}
		t := w.Records[k].Task
		for _, ref := range append(slices.Clone(list(t["depends_on"])), text(t["parent"])) {
			if ref != "" && !watch[ref] {
				watch[ref] = true
				queue = append(queue, ref)
			}
		}
	}
	return nil
}

// Transfers and sibling permutations must stay together even when they overlap.
func (b *Batch) link(left, right string) {
	b.linked[left] = append(b.linked[left], right)
	b.linked[right] = append(b.linked[right], left)
}

func (b *Batch) reject(k, reason string, written map[string]bool) bool {
	partial := false
	b.rejected[k] = reason
	queue := []string{k}
	for len(queue) > 0 {
		partial = partial || written[queue[0]]
		for _, neighbor := range b.linked[queue[0]] {
			if b.rejected[neighbor] == "" {
				b.rejected[neighbor] = "coupled with rejected task " + k
				queue = append(queue, neighbor)
			}
		}
		queue = queue[1:]
	}
	return partial
}

func (w *Workspace) Execute(c Caller, b Batch) error {
	if len(b.Problems) > 0 {
		return errors.New(strings.Join(b.Problems, "; "))
	}
	if len(b.Jobs) == 0 {
		return nil
	}
	if err := w.recheck(c, b); err != nil {
		return err
	}
	ops := w.operations(b)
	b.rejected = maps.Clone(b.rejected)
	var applied, remaining []string
	written := map[string]bool{}
	for i, op := range ops {
		label := fmt.Sprint(op.key, keys(op.changes))
		if b.rejected[op.key] != "" {
			remaining = append(remaining, label)
			continue
		}
		err := w.send(c, op.key, op.changes)
		if err == nil {
			applied = append(applied, label)
			written[op.key] = true
			continue
		}
		if len(applied) == 0 && errors.Is(err, ErrDrift) {
			return err
		}
		if errors.Is(err, module.ErrRejected) {
			if !b.reject(op.key, err.Error(), written) {
				remaining = append(remaining, label)
				continue
			}
		}
		for _, pending := range ops[i:] {
			remaining = append(remaining, fmt.Sprint(pending.key, keys(pending.changes)))
		}
		return fmt.Errorf("%s: %v; confirmed %v; remaining or unconfirmed %v; pull before retrying", op.key, err.Error(), applied, remaining)
	}
	if len(b.rejected) > 0 {
		var failures []string
		for _, k := range keys(b.rejected) {
			failures = append(failures, k+": "+b.rejected[k])
		}
		return fmt.Errorf("%s; confirmed %v; remaining %v", strings.Join(failures, "; "), applied, remaining)
	}
	return nil
}
