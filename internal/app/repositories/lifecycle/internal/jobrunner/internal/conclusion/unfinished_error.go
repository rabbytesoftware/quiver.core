package conclusion

type unfinishedError struct {
	cause error
}

func (e *unfinishedError) Error() string {
	return "not finished yet: " + e.cause.Error()
}
