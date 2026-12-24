//go:build !darwin

package download

import "errors"

func clone(
	_ string,
	_ string,
) error {
	return errors.ErrUnsupported
}
