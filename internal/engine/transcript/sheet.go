package transcript

import "os"

type Sheet struct {
	File     *os.File
	Position func() int64
}
