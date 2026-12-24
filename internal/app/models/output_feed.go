package models

type OutputFeed struct {
	Method      string
	ExecutionID string
	Text        <-chan string
	Err         func() error
}
