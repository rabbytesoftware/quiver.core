package guard

const MaxEntries = maxEntries

func RefuseRemoval(
	err error,
) Option {
	return func(g *Guard) {
		g.remove = func(string) error { return err }
	}
}

func LimitEntries(
	limit int,
) Option {
	return func(g *Guard) {
		g.maxEntries = limit
	}
}
