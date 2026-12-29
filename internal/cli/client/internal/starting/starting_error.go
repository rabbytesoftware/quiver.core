package starting

type startingError struct {
	reason string
}

func (e *startingError) Error() string {
	return "Core is starting: " + e.reason
}
