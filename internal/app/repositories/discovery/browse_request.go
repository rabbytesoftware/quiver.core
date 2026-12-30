package discovery

import "time"

// BrowseSource is one query-less search against the hosts that answer to Host.
// Host names a git host either by its full name or by its first label, so
// "github" reaches "github.com".
//
// MaxStars is an upper star bound where zero means unbounded; hosts whose
// search has no such filter ignore it.
type BrowseSource struct {
	Host         string
	Sort         string
	MinStars     int
	MaxStars     int
	PushedWithin time.Duration
	Limit        int
}

type BrowseRequest struct {
	Sources []BrowseSource
	Budget  int
	Want    int
}
