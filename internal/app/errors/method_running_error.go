package errors

type MethodRunningError struct {
	Method string
}

func NewMethodRunning(
	method string,
) error {
	return &MethodRunningError{Method: method}
}

func (e *MethodRunningError) Error() string {
	return ErrMethodRunning.Error()
}

func (e *MethodRunningError) Is(
	target error,
) bool {
	return target == ErrMethodRunning
}

func (e *MethodRunningError) Detail() map[string]any {
	return map[string]any{"method": e.Method}
}
