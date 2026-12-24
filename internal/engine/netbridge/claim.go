package netbridge

type claim int

const (
	unclaimed claim = iota
	claimedByAnother
	notClosedYet
)
