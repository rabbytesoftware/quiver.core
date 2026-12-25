package placement

import "context"

type Shelf interface {
	HasApp(
		ctx context.Context,
		workdir string,
	) (bool, error)
}
