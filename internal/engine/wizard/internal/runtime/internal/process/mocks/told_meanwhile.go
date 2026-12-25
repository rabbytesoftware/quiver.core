package mocks

import "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"

type ToldMeanwhile struct {
	program.Program
	Tell func()
}

func (m ToldMeanwhile) Look() {
	m.Program.Look()
	m.Tell()
}
