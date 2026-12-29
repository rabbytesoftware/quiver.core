package hold

import (
	"context"
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"

	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
)

const askEvery = 250 * time.Millisecond

func watch(
	_ *os.File,
	path string,
) (awaitReleased func(), forget func(), err error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, nil, err
	}
	return func() {
		for isHeld(name) {
			tick.Pause(context.Background(), askEvery)
		}
	}, func() {}, nil
}

func isHeld(
	name *uint16,
) bool {
	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
	}
	_ = windows.CloseHandle(handle)
	return false
}
