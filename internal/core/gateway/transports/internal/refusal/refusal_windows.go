//go:build windows

package refusal

import "golang.org/x/sys/windows"

const (
	connectionRefused = windows.WSAECONNREFUSED
	backlogFull       = windows.WSAEWOULDBLOCK
)
