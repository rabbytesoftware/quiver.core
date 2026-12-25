package errors

type namedError struct {
	cause    error
	code     string
	sentence func(err error) string
}
