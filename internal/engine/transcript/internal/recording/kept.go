package recording

type Kept struct {
	Text      []byte
	Next      int64
	Truncated bool
}
