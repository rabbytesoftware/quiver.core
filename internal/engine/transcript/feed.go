package transcript

type Feed interface {
	Parts() <-chan string
	Err() error
}

type feed struct {
	parts chan string
	err   error
}

func (f *feed) Parts() <-chan string {
	return f.parts
}

func (f *feed) Err() error {
	return f.err
}

func (f *feed) end(
	err error,
) {
	f.err = err
	close(f.parts)
}
