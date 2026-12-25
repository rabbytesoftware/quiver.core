package hold

type possession int

const (
	free possession = iota
	awaited
	closed
	lent
	kept
)

func (p possession) isTaken() bool {
	return p != free
}

func (p possession) isShut() bool {
	return p == closed || p == lent || p == kept
}

func (p possession) isClosed() bool {
	return p == closed || p == kept
}

func (p possession) String() string {
	if p == lent || p == kept {
		return "waiting for its app to be closed, to switch to another version"
	}
	return "switching to another version"
}
