package trim

import (
	"encoding/binary"
	"os"

	"golang.org/x/sys/windows"
)

const holeSize = 16

func dropBefore(
	file *os.File,
	from int64,
	_ []byte,
) (freed int64, err error) {
	if err := control(file, windows.FSCTL_SET_SPARSE, nil, 0); err != nil {
		return from, err
	}
	hole, err := binary.Append(nil, binary.LittleEndian, [2]int64{0, from})
	if err != nil {
		return from, err
	}
	return from, control(file, windows.FSCTL_SET_ZERO_DATA, &hole[0], holeSize)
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
