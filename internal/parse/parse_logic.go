// Package parse classifies lines of a .gitignore file into blank, comment, or entry.
package parse

import (
	"slices"
	"strings"
)

type Kind int

const (
	KindBlank Kind = iota
	KindComment
	KindEntry
)

type Line struct {
	LineNo int
	Kind   Kind
	Text   string
}

// Parse splits content into lines and classifies each. Trailing CR is stripped
// from Text so callers see canonical line content; Parse does not preserve
// line endings (rewrite.Apply handles that on the original byte stream). A
// byte order mark at the start is no part of the first line, as git reads it.
func Parse(content string) []Line {
	var lines []Line
	for line := range strings.Lines(strings.TrimPrefix(content, "\ufeff")) {
		text := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		lines = append(lines, Line{
			LineNo: len(lines) + 1,
			Kind:   classify(text),
			Text:   text,
		})
	}
	return lines
}

// Entries is the lines of content that are entries.
func Entries(content string) []Line {
	return slices.DeleteFunc(Parse(content), func(l Line) bool { return l.Kind != KindEntry })
}

// classify tells what a line is to git, to which only spaces are blank: a line
// of a tab is a pattern.
func classify(text string) Kind {
	if strings.Trim(text, " ") == "" {
		return KindBlank
	}
	if strings.HasPrefix(text, "#") {
		return KindComment
	}
	return KindEntry
}
