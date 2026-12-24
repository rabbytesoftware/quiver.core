package parentturn

type hold struct {
	by   Holder
	over chan struct{}
}
