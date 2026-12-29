package runtime

type Output struct {
	Text    string
	Next    int64
	Reset   bool
	Running bool
}
