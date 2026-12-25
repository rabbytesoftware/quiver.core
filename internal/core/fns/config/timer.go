package config

import "time"

type Timer interface {
	Reset(
		limit time.Duration,
	) bool
	Stop() bool
}
