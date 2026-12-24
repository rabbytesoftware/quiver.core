package note

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

const aside = ".new"

func Read[T any](
	root *os.Root,
	name string,
) (value T, err error) {
	raw, err := root.ReadFile(name)
	if err != nil {
		return value, fmt.Errorf("note: read: %w", err)
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("note: read %s: %w", name, err)
	}
	return value, nil
}

func Write[T any](
	root *os.Root,
	name string,
	value T,
) error {
	raw, err := json.Marshal(value)
	if err == nil {
		err = replace(root, name, raw)
	}
	if err != nil {
		return fmt.Errorf("note: write %s: %w", name, err)
	}
	return nil
}

func replace(
	root *os.Root,
	name string,
	raw []byte,
) error {
	file, err := root.OpenFile(name+aside, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	return root.Rename(name+aside, name)
}
