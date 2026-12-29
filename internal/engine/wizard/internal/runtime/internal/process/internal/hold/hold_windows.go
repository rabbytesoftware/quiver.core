package hold

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"

	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
)

const askEvery = 250 * time.Millisecond

func openToPrint(
	path string,
) (*os.File, error) {
	output, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	if _, err := output.Seek(0, io.SeekEnd); err != nil {
		return nil, errors.Join(err, output.Close())
	}
	return output, nil
}

func watch(
	_ *os.File,
	path string,
) (awaitReleased, forget func(), err error) {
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
