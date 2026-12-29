package bind

import (
	"context"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"gorm.io/gorm"
)

type Bound[T any] interface {
	asynx.Asynx[T]

	Durable(
		pattern string,
		fn asynxModels.DurableHandler[T],
	) error

	Sync(
		pattern string,
		fn SyncFn[T],
	) error

	Ready()

	Host() *gorm.DB

	Erase(
		ctx context.Context,
		aggregateID string,
	) error
}
