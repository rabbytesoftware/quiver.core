package shelltext

type kind int

const (
	command kind = iota
	backtick
	double
	arithmetic
	single
	comment
	document
	quotedDocument
)

func (k kind) runsCommands() bool {
	return k == command || k == backtick
}

func (k kind) readsNothing() bool {
	return k == single || k == comment || k == quotedDocument
}
