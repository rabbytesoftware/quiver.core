package scratch

import "github.com/go-git/go-billy/v5"

type file struct {
	billy.File
	budget *budget
}

func (f *file) Write(
	content []byte,
) (int, error) {
	if err := f.budget.spend(len(content)); err != nil {
		return 0, err
	}
	return f.File.Write(content)
}

func (f *file) Read(
	into []byte,
) (int, error) {
	if err := f.budget.ended(); err != nil {
		return 0, err
	}
	return f.File.Read(into)
}

func (f *file) ReadAt(
	into []byte,
	offset int64,
) (int, error) {
	if err := f.budget.ended(); err != nil {
		return 0, err
	}
	return f.File.ReadAt(into, offset)
}
