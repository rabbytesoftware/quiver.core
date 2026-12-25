package providers

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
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

type limitedHost struct {
	clock   time.Time
	answers []error
	asked   int
}

func (h *limitedHost) now() time.Time {
	return h.clock
}

func (h *limitedHost) load(
	context.Context,
) (domain.RepoMetadata, error) {
	h.asked++
	return domain.RepoMetadata{}, h.answers[h.asked-1]
}

func TestRepoMetadataCache_ALimitTheHostNames(
	t *testing.T,
) {
	const wait = 40 * time.Minute
	testCases := []struct {
		name   string
		answer error
		after  time.Duration
		want   error
		asked  int
	}{
		{name: "holds for every repository", answer: &RateLimitedError{Host: "github.com", RetryAfter: wait}, after: wait - time.Minute, want: &RateLimitedError{Host: "github.com", RetryAfter: time.Minute}, asked: 1},
		{name: "until it is over", answer: &RateLimitedError{Host: "github.com", RetryAfter: wait}, after: wait, asked: 2},
		{name: "one without a time holds nobody", answer: &RateLimitedError{Host: "github.com"}, asked: 2},
		{name: "nor does any other failure", answer: errors.New("broken"), asked: 2},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			host := &limitedHost{clock: time.Unix(1_000_000, 0), answers: []error{tc.answer, nil}}
			cache := newRepoMetadataCache(host.now)
			_, first := cache.get(context.Background(), "u/one", host.load)
			host.clock = host.clock.Add(tc.after)

			_, second := cache.get(context.Background(), "u/two", host.load)

			require.ErrorIs(t, first, tc.answer)
			assert.Equal(t, tc.want, second)
			assert.Equal(t, tc.asked, host.asked)
		})
	}
}

func TestRepoMetadataCache_WhoAsksAtOnceSharesTheRequest(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		cache := newRepoMetadataCache(time.Now)
		asked, letGo := make(chan struct{}, 2), make(chan struct{})
		load := func(
			context.Context,
		) (domain.RepoMetadata, error) {
			asked <- struct{}{}
			<-letGo
			return domain.RepoMetadata{Stars: new(120)}, nil
		}
		answers := make(chan domain.RepoMetadata, 2)
		ask := func() {
			answer, _ := cache.get(context.Background(), "u/r", load)
			answers <- answer
		}
		go ask()
		go ask()

		synctest.Wait()
		close(letGo)

		want := domain.RepoMetadata{Stars: new(120)}
		assert.Equal(t, []domain.RepoMetadata{want, want}, []domain.RepoMetadata{<-answers, <-answers})
		assert.Len(t, asked, 1)
	})
}

func TestRepoMetadataCache_AShortLimitIsOverWhenItSays(
	t *testing.T,
) {
	limit := &RateLimitedError{Host: "github.com", RetryAfter: time.Minute}
	host := &limitedHost{clock: time.Unix(1_000_000, 0), answers: []error{limit, nil}}
	cache := newRepoMetadataCache(host.now)
	_, first := cache.get(context.Background(), "u/r", host.load)
	host.clock = host.clock.Add(time.Minute)

	_, second := cache.get(context.Background(), "u/r", host.load)

	require.ErrorIs(t, first, limit)
	require.NoError(t, second)
	assert.Equal(t, 2, host.asked)
}
