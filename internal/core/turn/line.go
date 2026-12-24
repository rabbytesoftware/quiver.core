package turn

type line struct {
	first  chan struct{}
	length int
}

func newLine() *line {
	return &line{first: make(chan struct{}, 1)}
}
