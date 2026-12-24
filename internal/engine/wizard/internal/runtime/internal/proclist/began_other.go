//go:build darwin || windows

package proclist

import "time"

func BeganAt(
	entry Entry,
) (time.Time, error) {
	return entry.StartedAt, nil
}
