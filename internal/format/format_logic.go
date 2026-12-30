// Package format produces the human-readable stdout report.
package format

import (
	"fmt"
	"strings"
)

type Status int

const (
	Keep Status = iota
	Prune
)

type Entry struct {
	Status Status
	Text   string
}

type FileResult struct {
	Path    string
	Entries []Entry
}

// Check renders the default-mode report: one section per file followed by a
// summary that reflects whether any entry needs pruning.
func Check(files []FileResult) string {
	return render(files, false)
}

// Fix renders the same per-file body as Check, followed by a summary that
// reflects what was (or wasn't) actually removed.
func Fix(files []FileResult) string {
	return render(files, true)
}

func render(files []FileResult, fixed bool) string {
	var parts []string
	for _, f := range files {
		parts = append(parts, section(f))
	}
	return strings.Join(append(parts, summary(pruneCount(files), fixed)), "\n")
}

// section is the heading of a file and a line for each of its entries.
func section(f FileResult) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "=== %s (%d %s) ===\n", f.Path, len(f.Entries), entryWord(len(f.Entries)))
	for _, e := range f.Entries {
		label := "[KEEP]"
		if e.Status == Prune {
			label = "[PRUNE]"
		}
		fmt.Fprintf(&sb, "%-8s%s\n", label, e.Text)
	}
	return sb.String()
}

// pruneCount is how many entries of all the files are to prune.
func pruneCount(files []FileResult) int {
	count := 0
	for _, f := range files {
		for _, e := range f.Entries {
			if e.Status == Prune {
				count++
			}
		}
	}
	return count
}

func summary(pruned int, fixed bool) string {
	if fixed && pruned > 0 {
		return fmt.Sprintf("Pruned %d %s.\n", pruned, entryWord(pruned))
	}
	if pruned > 0 {
		return "Run with --fix to prune entries marked [PRUNE].\n"
	}
	return "No prunable entries found.\n"
}

func entryWord(n int) string {
	if n == 1 {
		return "entry"
	}
	return "entries"
}
