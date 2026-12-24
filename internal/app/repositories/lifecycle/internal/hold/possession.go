package hold

type possession int

const (
	free possession = iota
	closed
	lent
)

func (p possession) isTaken() bool {
	return p != free
}

func (p possession) isClosed() bool {
	return p == closed
}
