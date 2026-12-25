package errors

type detailedError interface {
	error
	Detail() map[string]any
}
