package command

import "strings"

const (
	documentSign = "<<"
	tabbedSign   = '-'
)

type document struct {
	end      string
	isTabbed bool
	line     strings.Builder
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
