package recommendationinternal

import (
	"slices"
	"strings"
	"time"
)

// Source is one query-less search a shelf is built from.
type Source struct {
	Host         string
	Sort         string
	MinStars     int
	MaxStars     int
	PushedWithin time.Duration
}

// Shelf is a named group of sources, already validated.
type Shelf struct {
	ID      string
	Title   string
	Limit   int
	Sources []Source
}

func (s Shelf) asksOneOf(
	busy map[string]time.Duration,
) bool {
	return slices.ContainsFunc(s.Sources, func(
		source Source,
	) bool {
		return source.isOneOf(busy)
	})
}

func (s Source) isOneOf(
	busy map[string]time.Duration,
) bool {
	for host := range busy {
		if host == s.Host || strings.HasPrefix(host, s.Host+".") {
			return true
		}
	}
	return false
}
