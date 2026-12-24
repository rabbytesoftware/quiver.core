package netbridge

type claim int

const (
	claimedByAnother claim = iota
	unclaimed
	notClosedYet
)
