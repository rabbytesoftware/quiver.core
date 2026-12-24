package claim

import (
	"errors"
	"os"
	"strings"
)

func SamePlace(
	path string,
	other string,
) bool {
	if path == other {
		return true
	}
	info, err := os.Stat(path)
	otherInfo, otherErr := os.Stat(other)
	if err == nil && otherErr == nil {
		return os.SameFile(info, otherInfo)
	}
	isOnlyOneThere := (err == nil && errors.Is(otherErr, os.ErrNotExist)) ||
		(otherErr == nil && errors.Is(err, os.ErrNotExist))
	return !isOnlyOneThere && strings.EqualFold(path, other)
}
