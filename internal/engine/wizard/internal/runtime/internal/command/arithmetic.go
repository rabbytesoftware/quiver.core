package command

const arithmeticDepth = 2

type arithmetic struct {
	depth     int
	wasOpened bool
}

func (a *arithmetic) take(
	r rune,
) {
	isBeginning := a.depth == 0 && a.wasOpened && r == '('
	a.wasOpened = r == '('
	switch {
	case isBeginning:
		a.depth = arithmeticDepth
	case a.depth > 0 && r == '(':
		a.depth++
	case a.depth > 0 && r == ')':
		a.depth--
	}
}

func (a *arithmetic) isOpen() bool {
	return a.depth > 0
}
