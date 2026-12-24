//go:build windows

package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"golang.org/x/sys/windows"
)

var errNoFile = errors.New("process: only a file can be handed to a program")

type streams struct {
	handles []windows.Handle
}

func streamsOf(
	cmd *exec.Cmd,
) (*streams, error) {
	s := &streams{}
	for _, stream := range []any{cmd.Stdin, cmd.Stdout, cmd.Stderr} {
		if err := s.add(stream); err != nil {
			s.close()
			return nil, err
		}
	}
	return s, nil
}

func (s *streams) add(
	stream any,
) error {
	if stream == nil {
		return s.addNothing()
	}
	file, isFile := stream.(*os.File)
	if !isFile {
		return errNoFile
	}
	return s.inherit(file)
}

func (s *streams) addNothing() error {
	nothing, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("process: %w", err)
	}
	return errors.Join(s.inherit(nothing), nothing.Close())
}

func (s *streams) inherit(
	file *os.File,
) error {
	self := windows.CurrentProcess()
	var handle windows.Handle
	err := windows.DuplicateHandle(self, windows.Handle(file.Fd()), self, &handle, 0, true, windows.DUPLICATE_SAME_ACCESS)
	if err != nil {
		return fmt.Errorf("process: hand %s down: %w", file.Name(), err)
	}
	s.handles = append(s.handles, handle)
	return nil
}

func (s *streams) close() {
	for _, handle := range s.handles {
		_ = windows.CloseHandle(handle)
	}
}
