package strategies

import "os"

type reportedFile struct {
	file     *os.File
	received int64
	total    *int64
	watch    *idleWatch
	report   func(received int64, total *int64)
}

func (f *reportedFile) Write(
	chunk []byte,
) (int, error) {
	f.watch.alive()
	written, err := f.file.Write(chunk)
	f.received += int64(written)
	f.report(f.received, f.total)
	return written, err
}
