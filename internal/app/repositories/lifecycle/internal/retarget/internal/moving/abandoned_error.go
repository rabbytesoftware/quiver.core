package moving

type AbandonedError struct {
	cause error
}

func (e *AbandonedError) Error() string {
	return "given up: " + e.cause.Error()
}

func (e *AbandonedError) Unwrap() error {
	return e.cause
}

func (e *AbandonedError) IsLasting() bool {
	return true
}
