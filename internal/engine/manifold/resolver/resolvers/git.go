package resolvers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers/internal/repofile"
)

const (
	repositoryLimit = 256 << 20
	fetchesAtOnce   = 2
)

type gitFetcher struct {
	files repofile.RepoFile
}

func NewGit(
	folder string,
) Fetcher {
	return &gitFetcher{files: repofile.New(folder, repositoryLimit, fetchesAtOnce)}
}

func (g *gitFetcher) CanResolve(
	_ domain.Namespace,
) bool {
	return true
}

func (g *gitFetcher) Fetch(
	ctx context.Context,
	namespace domain.Namespace,
	filePaths []string,
	timeout time.Duration,
) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	url := namespace.BareNamespace().CloneURL()
	content, path, err := g.files.Read(ctx, url, namespace.Ref(), filePaths)
	if err != nil {
		return nil, "", wrapFetchErr(err, url)
	}
	return content, path, nil
}

func wrapFetchErr(
	err error,
	url string,
) error {
	if errors.Is(err, repofile.ErrNoFile) || errors.Is(err, transport.ErrRepositoryNotFound) {
		return fmt.Errorf("%w: %s: %w", ErrNotFound, url, err)
	}
	if errors.Is(err, repofile.ErrTooLarge) {
		return fmt.Errorf("%w: %s: %w", ErrRepositoryTooLarge, url, err)
	}
	return fmt.Errorf("%w: fetch %s: %w", ErrFetchFailed, url, err)
}
