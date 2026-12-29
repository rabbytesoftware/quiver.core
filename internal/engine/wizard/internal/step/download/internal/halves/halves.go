package halves

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
)

const suffix = ".fetch-half"

type Halves interface {
	Claim(
		dst string,
		spare string,
	) (staged string, release func())

	Sweep(
		dir string,
	)
}

type halves struct {
	inUse sync.Map
}

func New() Halves {
	return &halves{}
}

func (h *halves) Claim(
	dst string,
	spare string,
) (staged string, release func()) {
	dir, base := filepath.Split(dst)
	half := filepath.Join(dir, "."+base+suffix)
	if _, isTaken := h.inUse.LoadOrStore(half, true); isTaken {
		return spare, func() { remove(spare) }
	}
	return half, func() { h.inUse.Delete(half) }
}

func (h *halves) Sweep(
	dir string,
) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		half := strings.TrimSuffix(entry.Name(), config.MarkSuffix)
		if strings.HasPrefix(half, ".") && strings.HasSuffix(half, suffix) {
			h.sweepUnused(filepath.Join(dir, half))
		}
	}
}

func (h *halves) sweepUnused(
	half string,
) {
	if _, isTaken := h.inUse.LoadOrStore(half, true); isTaken {
		return
	}
	defer h.inUse.Delete(half)
	remove(half)
}

func remove(
	half string,
) {
	_ = os.Remove(half)
	_ = os.Remove(half + config.MarkSuffix)
}
