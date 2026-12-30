package pattern

import "testing"

// The rules are those of gitignore(5): a separator at the beginning or in the
// middle of a pattern makes it relative to the directory of the .gitignore,
// and one without such a separator matches at any depth below it.
func TestReanchor(t *testing.T) {
	for _, tt := range []struct{ dir, pattern, want string }{
		// The root is where git reads the pattern from.
		{".", "a.log", "a.log"},
		{".", "/a.log", "/a.log"},
		{".", "b/c", "b/c"},
		// Any depth.
		{"d", "a.log", "/d/**/a.log"},
		{"d", "*", "/d/**/*"},
		{"d", "b/", "/d/**/b/"},
		{"d", "b/ ", "/d/**/b/ "},
		{"d", `\#x`, `/d/**/\#x`},
		{"d", `\!x`, `/d/**/\!x`},
		{"d", " a", "/d/**/ a"},
		{"d", "[ab].log", "/d/**/[ab].log"},
		{"d/e", "a.log", "/d/e/**/a.log"},
		// Relative to the directory.
		{"d", "/a.log", "/d/a.log"},
		{"d", "/b/", "/d/b/"},
		{"d", "b/c", "/d/b/c"},
		{"d", "**/a.log", "/d/**/a.log"},
		{"d", "b/**", "/d/b/**"},
		{"d", "b//", "/d/b//"},
		// Only one separator is the beginning, and nothing has two in a row.
		{"d", "//a", "/d//a"},
		// The name of a directory is no pattern.
		{"[ab]", "a", `/\[ab]/**/a`},
		{"a?c", "/a", `/a\?c/a`},
		{"s*", "a", `/s\*/**/a`},
		{`a\b`, "a", `/a\\b/**/a`},
		{"#x", "a", "/#x/**/a"},
		{"!x", "/a", "/!x/a"},
		{"é d", "a", "/é d/**/a"},
		// These name nothing, and would name the directory after it.
		{"d", "", ""},
		{"d", "/", "/"},
		{"d", "//", "//"},
		{"d", "/  ", "/  "},
		{"d", "  ", "  "},
	} {
		if got := Reanchor(tt.dir, tt.pattern); got != tt.want {
			t.Errorf("Reanchor(%q, %q) = %q, want %q", tt.dir, tt.pattern, got, tt.want)
		}
	}
}

func TestNamed(t *testing.T) {
	for _, tt := range []struct{ entry, want string }{
		{"a", "a"},
		{`\#a`, `\#a`},
		{`\!a`, `\!a`},
		{"a!", "a!"},
		{"", ""},
		{"!a", "a"},
		{"!/a", "/a"},
		{"!*.log ", "*.log "},
		{"!", ""},
		// After the "!" they are characters of the pattern.
		{"!#a", `\#a`},
		{"!!a", `\!a`},
		{"!!", `\!`},
		{`!\#a`, `\#a`},
		{"! #a", " #a"},
	} {
		if got := Named(tt.entry); got != tt.want {
			t.Errorf("Named(%q) = %q, want %q", tt.entry, got, tt.want)
		}
	}
}

func TestAnchored(t *testing.T) {
	for _, tt := range []struct {
		pattern string
		want    bool
	}{
		{"", false},
		{"a", false},
		{"a/", false},
		{"a/  ", false},
		{"/a", true},
		{"/a/", true},
		{"a/b", true},
		{"a/b/ ", true},
		{"**/a", true},
		{"a//", true},
		// An escaped space is a character after the separator.
		{`a/\ `, true},
		{`a\ `, false},
	} {
		if got := anchored(tt.pattern); got != tt.want {
			t.Errorf("anchored(%q) = %v, want %v", tt.pattern, got, tt.want)
		}
	}
}

func TestTrimTrailingSpaces(t *testing.T) {
	for _, tt := range []struct{ pattern, want string }{
		{"", ""},
		{"a", "a"},
		{"a ", "a"},
		{"a   ", "a"},
		{"  ", ""},
		{" a b ", " a b"},
		// Only spaces go.
		{"a\t", "a\t"},
		{"a \t", "a \t"},
		// A backslash protects the space after it, and not the next one.
		{`a\ `, `a\ `},
		{`a\  `, `a\ `},
		{`a \ `, `a \ `},
		// One that is protected itself protects nothing.
		{`a\\ `, `a\\`},
		{`a\\\ `, `a\\\ `},
		{`\a `, `\a`},
		// With nothing after it, git leaves the pattern alone.
		{`a\`, `a\`},
		{`a \`, `a \`},
	} {
		if got := trimTrailingSpaces(tt.pattern); got != tt.want {
			t.Errorf("trimTrailingSpaces(%q) = %q, want %q", tt.pattern, got, tt.want)
		}
	}
}
