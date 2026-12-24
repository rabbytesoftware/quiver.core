package shutdown

import "context"

func WaitFor(
	ctx context.Context,
	end func(),
) error {
	ended := make(chan struct{})
	go func() {
		end()
		close(ended)
	}()
	select {
	case <-ended:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
