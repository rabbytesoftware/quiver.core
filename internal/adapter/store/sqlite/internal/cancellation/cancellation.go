package cancellation

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

const (
	callback        = "quiver:cancellation"
	codeInterrupted = 9
)

type codedError interface {
	error
	Code() int
}

func Name(
	db *gorm.DB,
) error {
	return errors.Join(
		db.Callback().Query().After("gorm:query").Register(callback, putReasonFirst),
		db.Callback().Row().After("gorm:row").Register(callback, putReasonFirst),
	)
}

func putReasonFirst(
	db *gorm.DB,
) {
	reason := db.Statement.Context.Err()
	fault, ok := errors.AsType[codedError](db.Error)
	if reason == nil || !ok || fault.Code() != codeInterrupted {
		return
	}
	db.Error = fmt.Errorf("%w: %w", reason, db.Error)
}
