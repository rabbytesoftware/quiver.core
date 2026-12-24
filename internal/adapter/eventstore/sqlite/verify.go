package sqlite

import (
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite/internal/conn"
)

const (
	codeCorrupt     = 11
	codeNotDatabase = 26
	primaryCodeMask = 0xff
	soundDatabase   = "ok"
)

var ErrDamaged = errors.New("eventstore: the file is damaged")

type codedError interface {
	error
	Code() int
}

func Verify(
	path string,
) error {
	db, err := conn.Open(path)
	if err != nil {
		return verdictOf(err)
	}
	defer conn.Close(db)

	verdict := ""
	if err := db.Raw("PRAGMA quick_check(1)").Scan(&verdict).Error; err != nil {
		return verdictOf(err)
	}
	if verdict != soundDatabase {
		return fmt.Errorf("%w: %s", ErrDamaged, verdict)
	}
	return nil
}

func verdictOf(
	err error,
) error {
	coded, ok := errors.AsType[codedError](err)
	if !ok {
		return fmt.Errorf("verify: %w", err)
	}
	switch coded.Code() & primaryCodeMask {
	case codeCorrupt, codeNotDatabase:
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return fmt.Errorf("verify: %w", err)
}
