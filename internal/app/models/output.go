package models

type Output struct {
	Method      string
	ExecutionID string
	Text        string
	Truncated   bool
	Running     bool
}
