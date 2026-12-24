package recording

type Kept struct {
	Run     string
	Text    []byte
	Next    int64
	Dropped bool
}
