package models

import "context"

type Folders interface {
	ClaimedFolders(
		l Layout,
		claim Claim,
	) ([]string, error)
	TakeDown(
		ctx context.Context,
		folder string,
	) error
	PutBack(
		ctx context.Context,
		folder string,
	) error
}
