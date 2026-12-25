//go:build windows

package transports

import "golang.org/x/sys/windows"

const (
	connectionRefused = windows.WSAECONNREFUSED
	backlogFull       = windows.WSAEWOULDBLOCK
)
