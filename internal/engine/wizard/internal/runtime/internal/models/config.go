package models

import (
	"os"
	"time"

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
}

func NewConfig(
	command []string,
) *Config {
	return &Config{
		Command: command,
		WorkDir: ".",
		Env:     make(map[string]string),
	}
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
