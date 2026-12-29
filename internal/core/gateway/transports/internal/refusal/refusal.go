package refusal

import "errors"

func IsRefused(
	err error,
) bool {
	return errors.Is(err, connectionRefused)
}

func IsBacklogFull(
	err error,
) bool {
	return errors.Is(err, backlogFull)
}
