package scratch

import (
	"fmt"
	"sync/atomic"
)

type budget struct {
	limit int64
	spent atomic.Int64
	ended func() error
}

func (b *budget) spend(
	bytes int,
) error {
	if err := b.ended(); err != nil {
		return err
	}
	if b.spent.Add(int64(bytes)) > b.limit {
		return fmt.Errorf("%w: %d bytes", ErrFull, b.limit)
	}
	return nil
}
