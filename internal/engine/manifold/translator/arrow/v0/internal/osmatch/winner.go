package osmatch

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type winner struct {
	key  string
	tie  string
	rank int
}

func (w winner) against(
	key string,
	os domain.OS,
) winner {
	if !Matches(key, os) {
		return w
	}
	rank := Specificity(key)
	if rank > w.rank {
		return winner{key: key, rank: rank}
	}
	if rank == w.rank {
		w.tie = key
	}
	return w
}
