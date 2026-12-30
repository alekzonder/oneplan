package workspace

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/alekzonder/oneplan/internal/provider"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func terminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
func confirm(in io.Reader, out io.Writer) bool {
	fmt.Fprint(out, "Push changes? [y/N] ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil {
		return false
	}
	answer := strings.TrimSpace(line)
	return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")
}

func (w *Workspace) runBatch(cmd *cobra.Command, args []string, asJSON bool) error {
	tree, _ := cmd.Flags().GetString("tree")
	skip, _ := cmd.Flags().GetBool("skip-unavailable")
	if cmd.Flags().Changed("tree") && (tree == "" || len(args) != 0) {
		return fmt.Errorf("choose either tasks or --tree <root>")
	}
	if tree == "" && skip {
		return fmt.Errorf("--skip-unavailable requires --tree")
	}
	data, err := w.root.ReadFile("oneplan.yaml")
	if err != nil {
		return err
	}
	var c Caller
	if cmd.Name() != "diff" {
		p, err := provider.Open(data)
		if err != nil {
			return err
		}
		c, err = w.cached(p, p.Desc, false)
		if err != nil {
			return err
		}
		w.Fields = p.Desc.Fields
		w.Order = p.Desc.Order
	}
	if cmd.Name() == "sync" {
		err = w.Pull(c)
	} else {
		err = w.Organize(cmd.Name() == "diff")
	}
	if err != nil {
		return err
	}
	scope, err := w.Scope(args, tree, skip)
	if err != nil {
		return err
	}
	batch := w.Prepare(c, scope)
	yes, _ := cmd.Flags().GetBool("yes")
	out, in := cmd.OutOrStdout(), cmd.InOrStdin()
	canSend := cmd.Name() == "push" || yes
	ask := cmd.Name() == "sync" && !asJSON && !yes && terminal(in) && terminal(out)
	return w.submit(cmd, c, batch, data, canSend, ask, asJSON)
}

func (w *Workspace) submit(cmd *cobra.Command, c Caller, b Batch, data []byte, send, ask, asJSON bool) error {
	out := cmd.OutOrStdout()
	items := w.reportFor(true, &b)
	if !asJSON {
		w.printBatch(out, b, items)
	}
	var err error
	sent := false
	start := len(w.Log)
	switch {
	case len(b.Problems) > 0:
		err = fmt.Errorf("cannot send the selected changes")
	case len(b.Jobs) > 0 && (send || ask && confirm(cmd.InOrStdin(), out)):
		err = w.sendPreview(c, b, data)
		sent = err == nil
	}
	if errors.Is(err, ErrDrift) {
		if refreshErr := w.pull(c, true); refreshErr != nil {
			return errors.Join(err, refreshErr)
		}
		skip, _ := cmd.Flags().GetBool("skip-unavailable")
		scope, scopeErr := w.Scope(cmd.Flags().Args(), b.tree, skip)
		if scopeErr != nil {
			return errors.Join(err, scopeErr)
		}
		b = w.Prepare(c, scope)
		items = w.reportFor(true, &b)
		if !asJSON {
			fmt.Fprintln(out, "Updated preview")
			w.printBatch(out, b, items)
		}
	}
	if asJSON {
		result := Task{"snapshot": w.Time, "changes": items, "messages": w.Log, "problems": append(w.Problems, b.Problems...), "selected": keys(b.Selected), "added": keys(b.Added), "skipped": b.Skipped, "sent": sent}
		if len(b.OrderDiagnostics) > 0 {
			result["order_diagnostics"] = b.OrderDiagnostics
		}
		if err != nil {
			result["error"] = err.Error()
		}
		if e := json.NewEncoder(out).Encode(result); e != nil {
			return e
		}
	} else {
		for _, line := range w.Log[start:] {
			fmt.Fprintln(out, line)
		}
		for _, msg := range w.Problems {
			fmt.Fprintln(cmd.ErrOrStderr(), msg)
		}
	}
	if err == nil && len(w.Problems) > 0 {
		return fmt.Errorf("%d synchronization problems", len(w.Problems))
	}
	return err
}

func (w *Workspace) sendPreview(c Caller, b Batch, data []byte) error {
	now, err := w.root.ReadFile("oneplan.yaml")
	if err != nil || !bytes.Equal(data, now) {
		return fmt.Errorf("oneplan.yaml changed; review the new configuration before sending")
	}
	previous := w.Docs
	if err = w.scan(); err != nil {
		return err
	}
	if len(previous) != len(w.Docs) {
		return ErrDrift
	}
	for k, old := range previous {
		if d := w.Docs[k]; d == nil || old.Path != d.Path || !bytes.Equal(old.original, d.original) {
			return ErrDrift
		}
	}
	return w.Execute(c, b)
}

func (w *Workspace) printBatch(out io.Writer, b Batch, items []Task) {
	for _, line := range w.Log {
		if w.preview == nil {
			fmt.Fprintln(out, line)
		}
	}
	for _, k := range keys(b.Skipped) {
		fmt.Fprintln(out, "Skipped", k, b.Skipped[k])
	}
	if len(b.Added) > 0 {
		fmt.Fprintln(out, "Selected:", strings.Join(keys(b.Selected), ", "))
		fmt.Fprintln(out, "Also affected (importance only):", strings.Join(keys(b.Added), ", "))
	}
	w.printReport(out, items, true, len(b.Problems) > 0)
	for _, d := range b.OrderDiagnostics {
		fmt.Fprintln(out, d.Message)
	}
	for _, msg := range b.Problems {
		fmt.Fprintln(out, "  !", msg)
	}
}
