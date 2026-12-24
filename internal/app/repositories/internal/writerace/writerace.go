package writerace

import (
	"errors"

	asynxModels "github.com/char2cs/asynx/models"

	eventstoreSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
)

func Lost(
	err error,
) bool {
	return errors.Is(err, eventstoreSqlite.ErrVersionConflict) && !errors.Is(err, asynxModels.ErrDispatcherClosed)
}
