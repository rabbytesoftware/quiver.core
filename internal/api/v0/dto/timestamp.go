package dto

import (
	"time"
)

func timestampOf(
	at time.Time,
) string {
	if at.IsZero() {
		return ""
	}
	return at.Format(time.RFC3339)
}
