package hold

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

const askEvery = 250 * time.Millisecond

func mark(
	_ *os.File,
) error {
	return nil
}

func awaitFree(
	path string,
) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	asks := time.NewTicker(askEvery)
	defer asks.Stop()

	for isHeld(name) {
		<-asks.C
	}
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
