package config

import (
	"fmt"
	"sync"

	coreconfig "github.com/rabbytesoftware/quiver.core/internal/core/config"
)

type repository struct {
	editing    sync.Mutex
	configured func() (Data, []FieldError, error)
	save       func(
		data Data,
	) error
}

func New() Config {
	return &repository{configured: coreconfig.Configured, save: coreconfig.Save}
}

func (*repository) Running() Data {
	return coreconfig.Get().Config
}

func (r *repository) Configured() (Data, []FieldError, error) {
	return r.configured()
}

func (*repository) Defaults() Data {
	return coreconfig.Defaults()
}

func (*repository) Validate(
	data Data,
) []FieldError {
	return coreconfig.Validate(data)
}

func (r *repository) Edit(
	change func(
		configured Data,
	) (next Data, isChanged bool),
) error {
	r.editing.Lock()
	defer r.editing.Unlock()
	configured, _, err := r.configured()
	if err != nil {
		return fmt.Errorf("read configured: %w", err)
	}
	next, isChanged := change(configured)
	if !isChanged {
		return nil
	}
	if err := r.save(next); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}
