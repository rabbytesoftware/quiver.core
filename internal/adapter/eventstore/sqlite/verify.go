package sqlite

import (
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite/internal/conn"
	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite/internal/entries"
)

const soundDatabase = "ok"

func Verify(
	path string,
) error {
	db, err := conn.Open(path)
	if err != nil {
		return fmt.Errorf("verify: %w", entries.ReadFailure(err))
	}
	defer conn.Close(db)

	verdict := ""
	if err := db.Raw("PRAGMA quick_check(1)").Scan(&verdict).Error; err != nil {
		return fmt.Errorf("verify: %w", entries.ReadFailure(err))
	}
	if verdict != soundDatabase {
		return fmt.Errorf("%w: %s", ErrDamaged, verdict)
	}
	return nil
}
