package format

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"testing/quick"
)

var words = map[bool]string{true: "entry", false: "entries"}

// report is a set of files with the sections they are written as and the
// number of entries to prune.
func report(groups [][]uint8) (files []FileResult, body string, prunable int) {
	// The label column is eight characters wide, so entries line up whatever
	// their status.
	labels := map[Status]string{Keep: "[KEEP]  ", Prune: "[PRUNE] "}
	patterns := []string{"*.log", "!*.tmp", `\#literal`, " a b/ ", "日本語"}
	files = make([]FileResult, len(groups))
	sections := make([]string, len(groups))
	for i, group := range groups {
		files[i].Path = fmt.Sprintf("dir%d/日本語/.gitignore", i)
		section := fmt.Sprintf("=== %s (%d %s) ===\n", files[i].Path, len(group), words[len(group) == 1])
		for j, choice := range group {
			status := Keep
			if choice&1 != 0 {
				status = Prune
				prunable++
			}
			pattern := patterns[int(choice)%len(patterns)]
			text := fmt.Sprintf("%s<%d:%d>%s", pattern, i, j, pattern)
			files[i].Entries = append(files[i].Entries, Entry{Status: status, Text: text})
			section += labels[status] + text + "\n"
		}
		sections[i] = section
	}
	// A blank line separates the sections from each other and from the
	// summary.
	return files, strings.Join(append(sections, ""), "\n"), prunable
}

// checkReports runs property for the empty, singular, plural and multi-file
// boundaries as well as generated inputs.
func checkReports(t *testing.T, property func(groups [][]uint8) bool) {
	t.Helper()
	for _, groups := range [][][]uint8{nil, {nil}, {{0}}, {{1}}, {{1, 1, 0}}, {{1}, {0}}} {
		if !property(groups) {
			t.Fatalf("report contract failed for %v", groups)
		}
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 256, Rand: rand.New(rand.NewSource(1))}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckListsTheEntriesAndHowToPrune(t *testing.T) {
	checkReports(t, func(groups [][]uint8) bool {
		files, body, prunable := report(groups)
		want := body + "No prunable entries found.\n"
		if prunable > 0 {
			want = body + "Run with --fix to prune entries marked [PRUNE].\n"
		}
		got := Check(files)
		if got != want {
			t.Logf("Check:\n%s\nwant:\n%s", got, want)
		}
		return got == want
	})
}

func TestFixListsTheEntriesAndHowManyArePruned(t *testing.T) {
	checkReports(t, func(groups [][]uint8) bool {
		files, body, prunable := report(groups)
		want := body + "No prunable entries found.\n"
		if prunable > 0 {
			want = fmt.Sprintf("%sPruned %d %s.\n", body, prunable, words[prunable == 1])
		}
		got := Fix(files)
		if got != want {
			t.Logf("Fix:\n%s\nwant:\n%s", got, want)
		}
		return got == want
	})
}

func TestRenderIsTheSectionsAndThenTheSummary(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		checkReports(t, func(groups [][]uint8) bool {
			files, body, prunable := report(groups)
			got, want := render(files, fixed), body+summary(prunable, fixed)
			if got != want {
				t.Logf("render(fixed = %v):\n%s\nwant:\n%s", fixed, got, want)
			}
			return got == want
		})
	}
}

func TestSummarySaysWhatHappenedOrWhatToDo(t *testing.T) {
	for n := range 4 {
		check, fix := "No prunable entries found.\n", "No prunable entries found.\n"
		if n > 0 {
			check = "Run with --fix to prune entries marked [PRUNE].\n"
			fix = fmt.Sprintf("Pruned %d %s.\n", n, words[n == 1])
		}
		for fixed, want := range map[bool]string{false: check, true: fix} {
			if got := summary(n, fixed); got != want {
				t.Errorf("summary(%d, %v) = %q, want %q", n, fixed, got, want)
			}
		}
	}
}

func TestEntryWordIsSingularForOneOnly(t *testing.T) {
	for n, want := range map[int]string{0: "entries", 1: "entry", 2: "entries", 11: "entries"} {
		if got := entryWord(n); got != want {
			t.Errorf("entryWord(%d) = %q, want %q", n, got, want)
		}
	}
}
