package providers

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestRepoMetadataCache_Get_EvictsWhenFull(
	t *testing.T,
) {
	cache := newRepoMetadataCache(time.Now)
	load := func(context.Context) (domain.RepoMetadata, error) { return domain.RepoMetadata{}, nil }

	for i := range repoMetadataMaxEntries + 1 {
		_, err := cache.get(context.Background(), string(rune('a'+i%26))+time.Duration(i).String(), load)
		require.NoError(t, err)
	}

	assert.LessOrEqual(t, len(cache.entries), repoMetadataMaxEntries)
}

func TestRepoMetadataCache_Get_ACallerThatLeavesDoesNotWaitForTheHost(
	t *testing.T,
) {
	cache := newRepoMetadataCache(time.Now)
	asked := make(chan struct{}, 2)
	answer := make(chan domain.RepoMetadata)
	load := func(context.Context) (domain.RepoMetadata, error) {
		asked <- struct{}{}
		return <-answer, nil
	}
	ctx, leave := context.WithCancel(context.Background())
	left := make(chan error)
	go func() {
		_, err := cache.get(ctx, "github.com/u/r", load)
		left <- err
	}()
	<-asked

	leave()
	require.ErrorIs(t, <-left, context.Canceled)
	go func() { answer <- domain.RepoMetadata{Stars: new(120)} }()
	got, err := cache.get(context.Background(), "github.com/u/r", load)

	require.NoError(t, err)
	assert.Equal(t, domain.RepoMetadata{Stars: new(120)}, got)
	assert.Empty(t, asked)
}
