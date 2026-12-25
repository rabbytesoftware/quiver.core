package ownership

import (
	"errors"
	"fmt"
	"os"
)

func RemoveClaimed(
	claimed []string,
	keep map[string]bool,
) error {
	failures := []error{}
	for _, loc := range claimed {
		if keep[loc] {
			continue
		}
		failures = append(failures, remove(loc))
	}
	return errors.Join(failures...)
}

func remove(
	loc string,
) error {
	if err := os.RemoveAll(loc); err != nil {
		return fmt.Errorf("remove %s: %w", loc, err)
	}
	return nil
}
