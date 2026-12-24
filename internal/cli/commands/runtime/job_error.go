package runtime

type jobError struct {
	subject string
	message string
}

func (e jobError) Error() string {
	return e.subject + ": " + e.message
}
