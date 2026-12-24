package resolver

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers"
)

const defaultFetchTimeout = 30 * time.Second

type Resolver interface {
	ResolveArrow(
		ctx context.Context,
		namespace domain.Namespace,
	) ([]byte, string, error)

	ResolveFoundArrow(
		ctx context.Context,
		namespace domain.Namespace,
	) ([]byte, string, error)

	// ResolveArrowAt fetches a manifest at an explicit path within the
	// namespace's repository (markdown tried before YAML), for a
	// quiver-hosted arrow whose location was already looked up in its
	// owning collection.
	ResolveArrowAt(
		ctx context.Context,
		namespace domain.Namespace,
		path string,
	) ([]byte, string, error)

	ResolveCollection(
		ctx context.Context,
		namespace domain.Namespace,
	) ([]byte, error)
}

type resolver struct {
	timeout    time.Duration
	fetchers   []resolvers.Fetcher
	unattended []resolvers.Fetcher
}

func New(
	timeout time.Duration,
	lookup hosts.Lookup,
	cloneFolder string,
) Resolver {
	if timeout == 0 {
		timeout = defaultFetchTimeout
	}

	rawFiles := resolvers.NewHTTP(lookup)
	return &resolver{
		timeout:    timeout,
		fetchers:   []resolvers.Fetcher{rawFiles, resolvers.NewGit(cloneFolder)},
		unattended: []resolvers.Fetcher{rawFiles},
	}
}

func (r *resolver) ResolveArrow(
	ctx context.Context,
	namespace domain.Namespace,
) ([]byte, string, error) {
	if err := namespace.BareNamespace().Validate(); err != nil {
		return nil, "", fmt.Errorf("resolver: invalid namespace: %w", err)
	}
	return r.fetchManifest(ctx, namespace, []string{"ARROW.md", "arrow.yaml"})
}

func (r *resolver) ResolveFoundArrow(
	ctx context.Context,
	namespace domain.Namespace,
) ([]byte, string, error) {
	rawFilesOnly := &resolver{timeout: r.timeout, fetchers: r.unattended}
	return rawFilesOnly.ResolveArrow(ctx, namespace)
}

func (r *resolver) ResolveArrowAt(
	ctx context.Context,
	namespace domain.Namespace,
	path string,
) ([]byte, string, error) {
	if err := namespace.BareNamespace().Validate(); err != nil {
		return nil, "", fmt.Errorf("resolver: invalid namespace: %w", err)
	}
	if path == "" {
		return nil, "", fmt.Errorf("resolver: resolve arrow at %s: empty path", namespace)
	}
	return r.fetchManifest(ctx, namespace, []string{path + ".md", path + ".yaml"})
}

func (r *resolver) ResolveCollection(
	ctx context.Context,
	namespace domain.Namespace,
) ([]byte, error) {
	if err := namespace.BareNamespace().Validate(); err != nil {
		return nil, fmt.Errorf("resolver: invalid namespace: %w", err)
	}

	data, _, err := r.fetchManifest(ctx, namespace, []string{"COLLECTION.md", "collection.yaml"})
	return data, err
}

func (r *resolver) fetchManifest(
	ctx context.Context,
	namespace domain.Namespace,
	filePaths []string,
) ([]byte, string, error) {
	var failure, absence error

	for _, f := range r.fetchers {
		if !f.CanResolve(namespace) {
			continue
		}
		data, matchedPath, err := f.Fetch(ctx, namespace, filePaths, r.timeout)
		if err == nil {
			return data, matchedPath, nil
		}
		if errors.Is(err, resolvers.ErrAbsentAtRef) {
			return nil, "", missing(namespace, err)
		}
		failure, absence = classifyFailure(failure, absence, err)
	}

	if failure != nil {
		return nil, "", failure
	}
	if absence != nil {
		return nil, "", missing(namespace, absence)
	}
	return nil, "", fmt.Errorf("%w: no fetcher could resolve %s", resolvers.ErrFetchFailed, namespace)
}

func classifyFailure(
	failure error,
	absence error,
	err error,
) (error, error) {
	if errors.Is(err, resolvers.ErrNotFound) {
		return failure, err
	}
	return errors.Join(failure, err), absence
}

func missing(
	namespace domain.Namespace,
	absence error,
) error {
	return fmt.Errorf("%w: %s: %w", resolvers.ErrManifestNotFound, namespace, absence)
}
