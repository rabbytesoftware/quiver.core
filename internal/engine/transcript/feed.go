package transcript

type Feed interface {
	Run() string
	Parts() <-chan string
	Err() error
}

type feed struct {
	run   string
	parts chan string
	err   error
}

func (f *feed) Run() string {
	return f.run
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
