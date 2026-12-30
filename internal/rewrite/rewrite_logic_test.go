package rewrite

import "testing"

func TestApply(t *testing.T) {
	for _, tt := range []struct {
		content string
		drop    map[int]bool
		want    string
	}{
		{"", nil, ""},
		{"", map[int]bool{1: true}, ""},
		{"a\nb\nc\n", nil, "a\nb\nc\n"},
		{"a\nb\nc\n", map[int]bool{2: true}, "a\nc\n"},
		{"a\nb\nc\n", map[int]bool{1: true, 3: true}, "b\n"},
		{"a\nb\nc\n", map[int]bool{1: true, 2: true, 3: true}, ""},
		{"a\nb\n", map[int]bool{1: false, 2: true}, "a\n"},
		// No such line.
		{"a\nb\n", map[int]bool{-1: true, 0: true, 3: true}, "a\nb\n"},
		// The last line may have no end.
		{"a\nb", map[int]bool{1: true}, "b"},
		{"a\nb", map[int]bool{2: true}, "a\n"},
		{"a", map[int]bool{1: true}, ""},
		// Every other byte is kept, whatever ends the lines.
		{"# c\r\nold\r\n\n\tx  \r\r\n", map[int]bool{2: true}, "# c\r\n\n\tx  \r\r\n"},
		{"\ufeffa\nb\n", map[int]bool{2: true}, "\ufeffa\n"},
		{"日本\nnul\x00\xff\nx\n", map[int]bool{3: true}, "日本\nnul\x00\xff\n"},
		// A carriage return alone ends no line.
		{"a\rb\nc\n", map[int]bool{2: true}, "a\rb\n"},
	} {
		if got := Apply(tt.content, tt.drop); got != tt.want {
			t.Errorf("Apply(%q, %v) = %q, want %q", tt.content, tt.drop, got, tt.want)
		}
	}
}
