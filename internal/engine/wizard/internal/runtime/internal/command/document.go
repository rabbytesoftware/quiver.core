package command

import "strings"

const documentSign = "<<"

type document struct {
	end      string
	isTabbed bool
	line     strings.Builder
}

func newDocument(
	word string,
) *document {
	end, isTabbed := strings.CutPrefix(word, "-")
	return &document{end: end, isTabbed: isTabbed}
}

func (d *document) take(
	r rune,
) {
	if r == '\n' {
		d.line.Reset()
		return
	}
	d.line.WriteRune(r)
}

func (d *document) endsWith(
	next rune,
) bool {
	line := strings.TrimSuffix(d.line.String(), "\r")
	if d.isTabbed {
		line = strings.TrimLeft(line, "\t")
	}
	return next == '\n' && line == d.end
}
