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
		if err := os.RemoveAll(loc); err != nil {
			failures = append(failures, fmt.Errorf("remove %s: %w", loc, err))
		}
	}
	return errors.Join(failures...)
}
