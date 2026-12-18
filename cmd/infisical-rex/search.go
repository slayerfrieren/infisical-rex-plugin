package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Each word can match a different field. Prefer the path and only explain
// matches that the visible account name doesn't already account for.
func (r row) matches(terms []string, explain func(field, value string, start, end int)) bool {
	if len(terms) == 0 {
		return true
	}
	fields := [...]struct{ name, value string }{
		{"", r.Path}, {"type", r.Type}, {"access", r.Status},
		{"template", r.Template}, {"description", r.Description}, {"type", resourceLabel(r.Type)},
	}
	var explained [len(fields)]bool
words:
	for _, term := range terms {
		for i, field := range fields {
			lower := strings.ToLower(field.value)
			if pos := strings.Index(lower, term); pos >= 0 {
				if explain != nil && field.name != "" && !explained[i] {
					start := utf8.RuneCountInString(lower[:pos])
					explain(field.name, field.value, start, start+utf8.RuneCountInString(term))
					explained[i] = true
				}
				continue words
			}
		}
		return false
	}
	return true
}

func (m *model) matchHint() string {
	if m.query == "" || len(m.visible) == 0 {
		return ""
	}
	var hints []string
	m.selected().matches(strings.Fields(strings.ToLower(m.query)), func(field, value string, start, end int) {
		runes := []rune(printable(value))
		before := string(runes[:start])
		// Keep the match in view, including when a description is long.
		available := max(1, m.width-2*leftMargin-len("Matched ")-len(field)-3)
		if n := ansi.StringWidth(before) - max(0, available-ansi.StringWidth(string(runes[start:end]))-3); n > 0 {
			before = ansi.TruncateLeft(before, n+1, "…")
		}
		hints = append(hints, resource.Render(field+" · "+before)+highlight.Render(string(runes[start:end]))+resource.Render(string(runes[end:])))
	})
	if len(hints) == 0 {
		return ""
	}
	return emphasis.Render("Matched ") + strings.Join(hints, "   ")
}

func (m *model) resultCount() string {
	if m.loading() || m.manual || m.data.Error != "" {
		return ""
	}
	suffix := ""
	switch m.page {
	case requests:
		suffix = " pending"
	case favorites:
		suffix = " starred"
	}
	if suffix != "" && m.query == "" && m.folder == "" && m.kind == "" {
		return fmt.Sprintf("%d%s", m.total, suffix)
	}
	return fmt.Sprintf("%d / %d%s", len(m.visible), m.total, suffix)
}
