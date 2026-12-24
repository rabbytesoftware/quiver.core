package strategies

import "os"

type reportedFile struct {
	file     *os.File
	received int64
	total    *int64
	watch    *idleWatch
	speed    *speedFloor
	report   func(received int64, total *int64)
}

func (f *reportedFile) Write(
	chunk []byte,
) (int, error) {
	f.watch.alive()
	written, err := f.file.Write(chunk)
	f.received += int64(written)
	f.report(f.received, f.total)
	if err != nil {
		return written, err
	}
	return written, f.speed.count(written)
}
