package scratch

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

const headLimit = 2 * binary.MaxVarintLen64

type head struct {
	kept []byte
}

func (h *head) Write(
	content []byte,
) (int, error) {
	room := min(headLimit-len(h.kept), len(content))
	h.kept = append(h.kept, content[:room]...)
	return len(content), nil
}

func (h *head) secondNumber() (uint64, error) {
	numbers := bytes.NewReader(h.kept)
	if _, err := binary.ReadUvarint(numbers); err != nil {
		return 0, fmt.Errorf("scratch: size of a delta's base: %w", err)
	}
	second, err := binary.ReadUvarint(numbers)
	if err != nil {
		return 0, fmt.Errorf("scratch: size of a delta's file: %w", err)
	}
	return second, nil
}
