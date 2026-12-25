package reading

type Source interface {
	Read(
		from int64,
		limit int64,
	) ([]byte, int64, error)
	Changed() <-chan struct{}
	End() (int64, bool)
}
