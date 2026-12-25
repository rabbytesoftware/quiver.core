package moving

type undoneError struct {
	reason error
	cause  error
}

func (e *undoneError) Error() string {
	return e.reason.Error() + ", and a move could not be undone: " + e.cause.Error()
}
