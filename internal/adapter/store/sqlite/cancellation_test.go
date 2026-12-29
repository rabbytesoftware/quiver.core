package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestOpenDB_ARead_SaysWhetherItsCallerLeft(
	t *testing.T,
) {
	const interrupted, corrupt = driverFault(9), driverFault(11)
	find := func(db *gorm.DB) error { return db.Find(&[]testItem{}).Error }
	scan := func(db *gorm.DB) error { return db.Raw("SELECT * FROM test_items").Scan(&[]testItem{}).Error }
	testCases := []struct {
		name        string
		read        func(*gorm.DB) error
		fault       driverFault
		isLeft      bool
		isCancelled bool
	}{
		{name: "a find is interrupted as its caller left", read: find, fault: interrupted, isLeft: true, isCancelled: true},
		{name: "a scan is interrupted as its caller left", read: scan, fault: interrupted, isLeft: true, isCancelled: true},
		{name: "it is interrupted while its caller waits", read: find, fault: interrupted},
		{name: "the file is damaged as its caller leaves", read: find, fault: corrupt, isLeft: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db, err := OpenDB(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { _ = CloseDB(db) })
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			leave := func() {}
			if tc.isLeft {
				leave = cancel
			}
			db.Statement.ConnPool = &abandonedConn{ConnPool: db.Statement.ConnPool, leave: leave, fault: tc.fault}

			err = tc.read(db.WithContext(ctx))

			require.ErrorIs(t, err, tc.fault)
			assert.Equal(t, tc.isCancelled, errors.Is(err, context.Canceled))
		})
	}
}
