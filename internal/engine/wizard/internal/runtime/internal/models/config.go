package models

import (
	"os"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

type Config struct {
	Command   []string
	WorkDir   string
	Env       map[string]string
	Timeout   time.Duration
	Output    *os.File
	ShellWrap bool
	Own       []string
	Patience  time.Duration
	IsApart   func(
		entry proclist.Entry,
	) bool
	Record func(
		process domainRuntime.Process,
	) error
}

func NewConfig(
	command []string,
) *Config {
	return &Config{
		Command: command,
		WorkDir: ".",
		Env:     make(map[string]string),
		Record:  forNobody,
	}
}

func forNobody(
	domainRuntime.Process,
) error {
	return nil
}

func (c *Config) Validate() error {
	if len(c.Command) == 0 {
		return ErrEmptyCommand
	}
	if c.Timeout < 0 {
		return ErrInvalidTimeout
	}
	return nil
}
