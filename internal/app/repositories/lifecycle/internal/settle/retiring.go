package settle

import "context"

type Retiring interface {
	RetireLeft(
		ctx context.Context,
	)
}
