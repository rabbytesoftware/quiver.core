package shelltext

import (
	"slices"
	"strconv"
	"strings"
)

const (
	carrier = "QUIVER_TEXT_"
	escape  = `\`
	dollar  = "$"
)

type writer struct {
	reader *reader
	vars   map[string]string
	kept   []string
	env    map[string]string
	out    strings.Builder
}

func (w *writer) next() {
	if name, isName := w.reader.nameBehind(escape); isName && w.keeps(name) {
		w.reader.skip(len(escape))
	}
	if name, isName := w.reader.nameBehind(dollar); isName && w.keeps(name) {
		w.out.WriteString(escape + dollar)
		w.reader.skip(len(dollar))
	}
	name, isName := w.reader.name()
	if !isName {
		next := w.reader.next()
		w.out.WriteString(next.text)
		w.reader.follow(next)
		return
	}
	carrying := carrier + strconv.Itoa(len(w.env))
	w.out.WriteString(w.textOf(name, carrying))
	w.carry(name, carrying)
	w.reader.skip(len(asWritten(name)))
}

func (w *writer) keeps(
	name string,
) bool {
	_, isFilledIn := w.vars[name]
	return !isFilledIn || slices.Contains(w.kept, name)
}

func (w *writer) textOf(
	name string,
	carrying string,
) string {
	at := w.reader.top().kind
	switch {
	case !w.keeps(name):
		return w.vars[name]
	case at.readsNothing():
		return asWritten(name)
	case at.runsCommands():
		return `"` + asWritten(carrying) + `"`
	default:
		return asWritten(carrying)
	}
}

func (w *writer) carry(
	name string,
	carrying string,
) {
	if !w.keeps(name) {
		return
	}
	if !w.reader.top().kind.readsNothing() {
		w.env[carrying] = asWritten(name)
	}
	variable := variableOf(name)
	if _, isThere := w.env[variable]; variable == "" || isThere && variable != name {
		return
	}
	w.env[variable] = asWritten(name)
}
