package logger

import (
	"errors"
	"io"
)

type tee struct {
	outputs []io.Writer
}

func (t *tee) Write(
	line []byte,
) (int, error) {
	var errs []error
	for _, output := range t.outputs {
		_, err := output.Write(line)
		errs = append(errs, err)
	}
	return len(line), errors.Join(errs...)
}
