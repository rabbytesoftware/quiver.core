package conclusion

import "fmt"

type PostponedError struct {
	cause error
}

func (e *PostponedError) Error() string {
	return fmt.Sprintf("not done yet: %s", e.cause)
}

func (e *PostponedError) Unwrap() error {
	return e.cause
}
