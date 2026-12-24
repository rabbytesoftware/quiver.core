package netbridge

type ReservedPort struct {
	Name     string
	Protocol Protocol
	Number   int
	Open     bool
}
