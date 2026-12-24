package shelltext

import (
	"slices"
	"strconv"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	nameOpen  = "${"
	nameClose = "}"
	carrier   = "QUIVER_TEXT_"
)

type writer struct {
	reader *reader
	vars   map[string]string
	kept   []string
	env    map[string]string
	out    strings.Builder
}

func (w *writer) next() {
	if name, isName := w.reader.escapedName(); isName && w.keeps(name) {
		w.reader.skip(len(`\`))
	}
	name, isName := w.reader.name()
	if !isName {
		w.out.WriteString(w.reader.take())
		return
	}
	w.out.WriteString(w.textOf(name))
	w.reader.skip(len(nameOpen + name + nameClose))
}

func (w *writer) keeps(
	name string,
) bool {
	_, isFilledIn := w.vars[name]
	return !isFilledIn || slices.Contains(w.kept, name)
}

func (w *writer) textOf(
	name string,
) string {
	if !w.keeps(name) {
		return w.vars[name]
	}
	written, at := nameOpen+name+nameClose, w.reader.kind()
	if at.readsNothing() {
		return written
	}
	carried := nameOpen + w.carry(name, written) + nameClose
	if at.runsCommands() {
		return `"` + carried + `"`
	}
	return carried
}

func (w *writer) carry(
	name string,
	written string,
) string {
	if domain.IsReservedVariable(name) {
		w.env[name] = written
	}
	carrying := carrier + strconv.Itoa(len(w.env))
	w.env[carrying] = written
	return carrying
}
