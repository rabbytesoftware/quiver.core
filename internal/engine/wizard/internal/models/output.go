package models

import "os"

type Output struct {
	File     *os.File
	Position func() int64
}

func (o Output) End() int64 {
	if o.Position == nil {
		return 0
	}
	return o.Position()
}
