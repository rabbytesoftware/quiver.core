package repofile

import (
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
)

const mostLinks = 40

func follow(
	ctx context.Context,
	tree *object.Tree,
	path string,
	read func(
		ctx context.Context,
		blob plumbing.Hash,
	) ([]byte, error),
) ([]byte, error) {
	for range mostLinks {
		at, rest, entry, err := firstLinkOrEnd(tree, path)
		if err != nil {
			return nil, err
		}
		content, err := read(ctx, entry.Hash)
		if err != nil || entry.Mode != filemode.Symlink {
			return content, err
		}
		path = pathpkg.Join(pathpkg.Dir(at), string(content), rest)
		if pathpkg.IsAbs(string(content)) || leadsOut(path) {
			return nil, fmt.Errorf("%w: a link leads to no file of the repository", ErrNoFile)
		}
	}
	return nil, fmt.Errorf("%w: links lead in a circle", ErrNoFile)
}

func leadsOut(
	path string,
) bool {
	return path == "." || path == ".." || strings.HasPrefix(path, "../")
}

func firstLinkOrEnd(
	tree *object.Tree,
	path string,
) (at string, rest string, entry *object.TreeEntry, err error) {
	parts := strings.Split(path, "/")
	for i := range parts {
		at, rest = strings.Join(parts[:i+1], "/"), strings.Join(parts[i+1:], "/")
		entry, err = entryAt(tree, at)
		if err != nil {
			return "", "", nil, err
		}
		if entry.Mode != filemode.Dir {
			break
		}
	}
	if entry.Mode == filemode.Symlink || entry.Mode.IsFile() && rest == "" {
		return at, rest, entry, nil
	}
	return "", "", nil, fmt.Errorf("%w: %s", ErrNoFile, path)
}

func entryAt(
	tree *object.Tree,
	path string,
) (*object.TreeEntry, error) {
	entry, err := tree.FindEntry(path)
	if errors.Is(err, object.ErrEntryNotFound) || errors.Is(err, object.ErrDirectoryNotFound) {
		return nil, fmt.Errorf("%w: %s", ErrNoFile, path)
	}
	return entry, err
}
