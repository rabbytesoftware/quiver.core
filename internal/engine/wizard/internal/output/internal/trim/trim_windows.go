package trim

import (
	"encoding/binary"
	"os"

	"golang.org/x/sys/windows"
)

const holeSize = 16

func FreedBy(
	from int64,
) int64 {
	return from
}

func dropBefore(
	file *os.File,
	from int64,
) error {
	if err := control(file, windows.FSCTL_SET_SPARSE, nil, 0); err != nil {
		return err
	}
	hole, err := binary.Append(nil, binary.LittleEndian, [2]int64{0, from})
	if err != nil {
		return err
	}
	return control(file, windows.FSCTL_SET_ZERO_DATA, &hole[0], holeSize)
}

func control(
	file *os.File,
	code uint32,
	input *byte,
	size uint32,
) error {
	var returned uint32
	return windows.DeviceIoControl(windows.Handle(file.Fd()), code, input, size, nil, 0, &returned, nil)
}
