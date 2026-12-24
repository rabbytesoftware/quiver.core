package errors

import "fmt"

type FileError struct {
	reason error
	url    string
	cause  error
}

func NewFileError(
	reason error,
	url string,
	cause error,
) *FileError {
	return &FileError{reason: reason, url: url, cause: cause}
}

func (e *FileError) Error() string {
	return fmt.Sprintf("%s: %s: %s", e.reason, e.url, e.cause)
}

func (e *FileError) Unwrap() []error {
	return []error{e.reason, e.cause}
}

func (e *FileError) Detail() map[string]any {
	return map[string]any{"url": e.url}
}
