package command

import "strings"

type word struct {
	text      string
	isQuoted  bool
	isNameRaw bool
}

func (w word) asWritten() string {
	if !w.isQuoted {
		return w.text
	}
	return `"` + w.text + `"`
}

func (w word) isAssignment() bool {
	name, _, isAssigned := strings.Cut(w.text, "=")
	return isAssigned && name != "" && (!w.isQuoted || w.isNameRaw) && !strings.ContainsAny(name, `/\-`)
}
