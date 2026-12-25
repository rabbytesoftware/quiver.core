package turn

type turn struct {
	held   chan struct{}
	shared int
}
