package download

import (
	"context"
	"errors"
	"io"
)

const copiedAtOnce = 1 << 20

func copyUntilCancelled(
	ctx context.Context,
	to io.Writer,
	from io.Reader,
) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := io.CopyN(to, from, copiedAtOnce)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
