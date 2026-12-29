package resolvers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	pathpkg "path"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/storage/filesystem"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	repositoryLimit = 256 << 20
	unpackedLimit   = 128 << 20
	manifestLimit   = 4 << 20
	mostLinks       = 40
	clonedRef       = "refs/heads/manifest"
)

type gitFetcher struct {
	folder   string
	limit    int64
	unpacked uint64
}

func NewGit(
	folder string,
) Fetcher {
	return &gitFetcher{folder: folder, limit: repositoryLimit, unpacked: unpackedLimit}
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
	content, path, err := g.fetchFile(ctx, url, namespace.Ref(), filePaths)
	if err != nil {
		return nil, "", wrapFetchErr(err, url)
	}
	return content, path, nil
}

func (g *gitFetcher) fetchFile(
	ctx context.Context,
	url string,
	ref string,
	filePaths []string,
) ([]byte, string, error) {
	folder, err := newCloneFolder(g.folder, g.limit, ctx.Err)
	if err != nil {
		return nil, "", err
	}
	defer removeClone(ctx, folder)

	objects := filesystem.NewStorage(folder, cache.NewObjectLRUDefault())
	tree, err := cloneTree(ctx, &cloneStorage{Storage: objects, folder: folder, limit: g.unpacked}, url, ref)
	if err != nil {
		return nil, "", err
	}
	for _, filePath := range filePaths {
		content, err := readFile(tree, filePath)
		if !isNoFile(err) {
			return content, filePath, err
		}
	}
	return nil, "", fmt.Errorf("%w: none of %v found", ErrNotFound, filePaths)
}

func removeClone(
	ctx context.Context,
	folder *cloneFolder,
) {
	if err := folder.remove(); err != nil {
		slog.WarnContext(ctx, "resolver: remove a clone", "err", err)
	}
}

func cloneTree(
	ctx context.Context,
	storage *cloneStorage,
	url string,
	ref string,
) (*object.Tree, error) {
	repo, err := gogit.Init(storage, nil)
	if err != nil {
		return nil, err
	}
	remote, err := repo.CreateRemoteAnonymous(&config.RemoteConfig{Name: "anonymous", URLs: []string{url}})
	if err != nil {
		return nil, err
	}
	if ref == "" {
		ref = "HEAD"
	}
	wanted := []config.RefSpec{config.RefSpec(ref + ":" + clonedRef)}
	if err := remote.FetchContext(ctx, &gogit.FetchOptions{RefSpecs: wanted, Depth: 1, Tags: gogit.NoTags}); err != nil {
		return nil, err
	}
	hash, err := repo.ResolveRevision(clonedRef)
	if err != nil {
		return nil, err
	}
	commit, err := repo.CommitObject(*hash)
	if err != nil {
		return nil, err
	}
	return commit.Tree()
}

func readFile(
	tree *object.Tree,
	filePath string,
) ([]byte, error) {
	for range mostLinks {
		size, err := tree.Size(filePath)
		if err != nil {
			return nil, err
		}
		if size > manifestLimit {
			return nil, fmt.Errorf("%w: %s: %d bytes", ErrManifestTooLarge, filePath, size)
		}
		file, err := tree.File(filePath)
		if err != nil {
			return nil, err
		}
		content, err := file.Contents()
		if err != nil || file.Mode != filemode.Symlink {
			return []byte(content), err
		}
		if pathpkg.IsAbs(content) {
			return nil, fmt.Errorf("%w: a link leads out of the repository", object.ErrFileNotFound)
		}
		filePath = pathpkg.Join(pathpkg.Dir(filePath), content)
	}
	return nil, fmt.Errorf("%w: links lead in a circle", object.ErrFileNotFound)
}

func isNoFile(
	err error,
) bool {
	return errors.Is(err, object.ErrEntryNotFound) || errors.Is(err, object.ErrFileNotFound) ||
		errors.Is(err, plumbing.ErrObjectNotFound)
}

func wrapFetchErr(
	err error,
	cloneURL string,
) error {
	if errors.Is(err, ErrNotFound) || errors.Is(err, transport.ErrRepositoryNotFound) {
		return fmt.Errorf("%w: %s: %w", ErrNotFound, cloneURL, err)
	}
	return fmt.Errorf("%w: clone %s: %w", ErrFetchFailed, cloneURL, gitRefusal(err))
}
