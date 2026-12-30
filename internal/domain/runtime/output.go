package runtime

type Output struct {
	ExecutionID string
	Text        string
	Next        int64
	Reset       bool
	Running     bool
}
