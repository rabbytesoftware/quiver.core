package lifecycle

type turn struct {
	held   chan struct{}
	shared int
}
