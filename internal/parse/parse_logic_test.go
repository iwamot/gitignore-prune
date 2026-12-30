package parse

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		content string
		want    []Line
	}{
		{"", nil},
		{"\n", []Line{{1, KindBlank, ""}}},
		{
			"# c\n\n*.log\r\n#x\n",
			[]Line{{1, KindComment, "# c"}, {2, KindBlank, ""}, {3, KindEntry, "*.log"}, {4, KindComment, "#x"}},
		},
		// The last line may have no end.
		{"a\nb", []Line{{1, KindEntry, "a"}, {2, KindEntry, "b"}}},
		{"a\r", []Line{{1, KindEntry, "a"}}},
		// git takes one carriage return off the end, and none from within.
		{"a\r\r\nb\rc\n", []Line{{1, KindEntry, "a\r"}, {2, KindEntry, "b\rc"}}},
		{"a  \n  b\n", []Line{{1, KindEntry, "a  "}, {2, KindEntry, "  b"}}},
		// A byte order mark is skipped at the start only.
		{"\ufeff# c\n", []Line{{1, KindComment, "# c"}}},
		{"\ufeff", nil},
		{"a\n\ufeff# c\n", []Line{{1, KindEntry, "a"}, {2, KindEntry, "\ufeff# c"}}},
		{"nul\x00\xff\n", []Line{{1, KindEntry, "nul\x00\xff"}}},
	} {
		if got := Parse(tt.content); !slices.Equal(got, tt.want) {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.content, got, tt.want)
		}
	}
}

func TestEntries(t *testing.T) {
	for _, tt := range []struct {
		content string
		want    []Line
	}{
		{"", nil},
		{"# c\n\n  \n", nil},
		{"# c\n*.log\n\n#x\r\n!a\r\n", []Line{{2, KindEntry, "*.log"}, {5, KindEntry, "!a"}}},
		{"a\nb", []Line{{1, KindEntry, "a"}, {2, KindEntry, "b"}}},
	} {
		if got := Entries(tt.content); !slices.Equal(got, tt.want) {
			t.Errorf("Entries(%q) = %+v, want %+v", tt.content, got, tt.want)
		}
	}
}

func TestClassify(t *testing.T) {
	for _, tt := range []struct {
		text string
		want Kind
	}{
		{"", KindBlank},
		{" ", KindBlank},
		{"   ", KindBlank},
		// Git takes no other white space for blank.
		{"\t", KindEntry},
		{" \t ", KindEntry},
		{"\u2003", KindEntry},
		{"#", KindComment},
		{"# *.log", KindComment},
		{"##", KindComment},
		// Only at the very start, and not escaped.
		{" # c", KindEntry},
		{`\#c`, KindEntry},
		{"a # c", KindEntry},
		{"!#c", KindEntry},
		{"*.log", KindEntry},
		{"/", KindEntry},
		{"日本", KindEntry},
	} {
		if got := classify(tt.text); got != tt.want {
			t.Errorf("classify(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}
