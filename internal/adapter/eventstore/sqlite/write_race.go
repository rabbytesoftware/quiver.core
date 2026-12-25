package sqlite

import (
	"errors"

	asynxModels "github.com/char2cs/asynx/models"
)

func IsLostRace(
	err error,
) bool {
	return errors.Is(err, ErrVersionConflict) && !errors.Is(err, asynxModels.ErrDispatcherClosed)
}
