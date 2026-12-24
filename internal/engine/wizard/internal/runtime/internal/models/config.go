package models

import (
	"os"
	"time"
)

type Config struct {
	Command   []string
	WorkDir   string
	Env       map[string]string
	Timeout   time.Duration
	Output    *os.File
	ShellWrap bool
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
