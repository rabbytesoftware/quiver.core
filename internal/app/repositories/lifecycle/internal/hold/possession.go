package hold

type possession int

const (
	free possession = iota
	awaited
	closed
	lent
)

func (p possession) isTaken() bool {
	return p != free
}

func (p possession) isShut() bool {
	return p == closed || p == lent
}

func (p possession) isClosed() bool {
	return p == closed
}

func (p possession) String() string {
	if p == lent {
		return "waiting for its app to be closed, to switch to another version"
	}
	return "switching to another version"
}
