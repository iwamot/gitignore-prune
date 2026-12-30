package format

import "testing"

var (
	noEntries = FileResult{Path: "a b/.gitignore"}
	keeps     = FileResult{Path: ".gitignore", Entries: []Entry{{Keep, "*.log"}}}
	prunes    = FileResult{Path: "日本/.gitignore", Entries: []Entry{{Prune, " a b/ "}, {Keep, `\#x`}, {Prune, "!%s"}}}
	prunesOne = FileResult{Path: "x/.gitignore", Entries: []Entry{{Prune, "old/"}}}
)

func TestCheck(t *testing.T) {
	for _, tt := range []struct {
		files []FileResult
		want  string
	}{
		{nil, "No prunable entries found.\n"},
		{[]FileResult{keeps}, "=== .gitignore (1 entry) ===\n[KEEP]  *.log\n\nNo prunable entries found.\n"},
		{[]FileResult{prunesOne}, "=== x/.gitignore (1 entry) ===\n[PRUNE] old/\n\nRun with --fix to prune entries marked [PRUNE].\n"},
	} {
		if got := Check(tt.files); got != tt.want {
			t.Errorf("Check(%+v) = %q, want %q", tt.files, got, tt.want)
		}
	}
}

func TestFix(t *testing.T) {
	for _, tt := range []struct {
		files []FileResult
		want  string
	}{
		{nil, "No prunable entries found.\n"},
		{[]FileResult{keeps}, "=== .gitignore (1 entry) ===\n[KEEP]  *.log\n\nNo prunable entries found.\n"},
		{[]FileResult{prunesOne}, "=== x/.gitignore (1 entry) ===\n[PRUNE] old/\n\nPruned 1 entry.\n"},
	} {
		if got := Fix(tt.files); got != tt.want {
			t.Errorf("Fix(%+v) = %q, want %q", tt.files, got, tt.want)
		}
	}
}

func TestRender(t *testing.T) {
	for _, tt := range []struct {
		files []FileResult
		fixed bool
		want  string
	}{
		{nil, false, "No prunable entries found.\n"},
		{[]FileResult{noEntries}, true, "=== a b/.gitignore (0 entries) ===\n\nNo prunable entries found.\n"},
		{
			[]FileResult{keeps, noEntries, prunes},
			false,
			"=== .gitignore (1 entry) ===\n[KEEP]  *.log\n\n" +
				"=== a b/.gitignore (0 entries) ===\n\n" +
				"=== 日本/.gitignore (3 entries) ===\n[PRUNE]  a b/ \n[KEEP]  \\#x\n[PRUNE] !%s\n\n" +
				"Run with --fix to prune entries marked [PRUNE].\n",
		},
		{
			[]FileResult{prunesOne, prunes},
			true,
			"=== x/.gitignore (1 entry) ===\n[PRUNE] old/\n\n" +
				"=== 日本/.gitignore (3 entries) ===\n[PRUNE]  a b/ \n[KEEP]  \\#x\n[PRUNE] !%s\n\n" +
				"Pruned 3 entries.\n",
		},
	} {
		if got := render(tt.files, tt.fixed); got != tt.want {
			t.Errorf("render(%+v, %v) = %q, want %q", tt.files, tt.fixed, got, tt.want)
		}
	}
}

func TestSection(t *testing.T) {
	for _, tt := range []struct {
		file FileResult
		want string
	}{
		{noEntries, "=== a b/.gitignore (0 entries) ===\n"},
		{keeps, "=== .gitignore (1 entry) ===\n[KEEP]  *.log\n"},
		{prunes, "=== 日本/.gitignore (3 entries) ===\n[PRUNE]  a b/ \n[KEEP]  \\#x\n[PRUNE] !%s\n"},
	} {
		if got := section(tt.file); got != tt.want {
			t.Errorf("section(%+v) = %q, want %q", tt.file, got, tt.want)
		}
	}
}

func TestPruneCount(t *testing.T) {
	for _, tt := range []struct {
		files []FileResult
		want  int
	}{
		{nil, 0},
		{[]FileResult{noEntries, keeps}, 0},
		{[]FileResult{prunes, keeps, prunesOne}, 3},
	} {
		if got := pruneCount(tt.files); got != tt.want {
			t.Errorf("pruneCount(%+v) = %d, want %d", tt.files, got, tt.want)
		}
	}
}

func TestSummary(t *testing.T) {
	for _, tt := range []struct {
		pruned int
		fixed  bool
		want   string
	}{
		{0, false, "No prunable entries found.\n"},
		{0, true, "No prunable entries found.\n"},
		{1, false, "Run with --fix to prune entries marked [PRUNE].\n"},
		{2, false, "Run with --fix to prune entries marked [PRUNE].\n"},
		{1, true, "Pruned 1 entry.\n"},
		{2, true, "Pruned 2 entries.\n"},
	} {
		if got := summary(tt.pruned, tt.fixed); got != tt.want {
			t.Errorf("summary(%d, %v) = %q, want %q", tt.pruned, tt.fixed, got, tt.want)
		}
	}
}

func TestEntryWord(t *testing.T) {
	for _, tt := range []struct {
		n    int
		want string
	}{
		{0, "entries"},
		{1, "entry"},
		{2, "entries"},
		{11, "entries"},
	} {
		if got := entryWord(tt.n); got != tt.want {
			t.Errorf("entryWord(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}
