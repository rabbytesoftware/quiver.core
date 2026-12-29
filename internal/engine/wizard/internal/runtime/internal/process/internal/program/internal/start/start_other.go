//go:build darwin || windows

package start

import (
	"context"
	"strconv"
)

func markOfThisBoot(
	_ context.Context,
) (func(created int64) string, error) {
	return func(
		created int64,
	) string {
		return strconv.FormatInt(created, 10)
	}, nil
}

func isSame(
	saved string,
	seen string,
) bool {
	return saved != "" && saved == seen
}
