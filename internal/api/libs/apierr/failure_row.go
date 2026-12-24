package apierr

type failureRow struct {
	cause    error
	status   int
	code     string
	sentence func(err error) string
}
