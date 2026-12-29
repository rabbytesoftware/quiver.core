package cancellation

import (
	"context"
	"database/sql"

	"gorm.io/gorm"
)

type abandonedConn struct {
	gorm.ConnPool
	leave context.CancelFunc
	fault error
}

func (c *abandonedConn) QueryContext(
	_ context.Context,
	_ string,
	_ ...any,
) (*sql.Rows, error) {
	c.leave()
	return nil, c.fault
}
