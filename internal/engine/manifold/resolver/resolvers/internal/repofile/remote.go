package repofile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/sideband"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver/resolvers/internal/repofile/internal/scratch"
)

type remote struct {
	url string
}

func (r *remote) session() (transport.UploadPackSession, error) {
	endpoint, err := transport.NewEndpoint(r.url)
	if err != nil {
		return nil, err
	}
	host, err := client.NewClient(endpoint)
	if err != nil {
		return nil, err
	}
	return host.NewUploadPackSession(endpoint, nil)
}

func (r *remote) fetch(
	ctx context.Context,
	into scratch.Scratch,
	want func(
		offer *packp.AdvRefs,
	) (*packp.UploadPackRequest, error),
) (err error) {
	session, err := r.session()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, session.Close()) }()

	offer, err := session.AdvertisedReferencesContext(ctx)
	if err != nil {
		return err
	}
	request, err := want(offer)
	if err != nil {
		return err
	}
	answer, err := session.UploadPack(ctx, request)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, answer.Close()) }()
	return into.Take(unwrapped(request.Capabilities, answer))
}

func isHostFailure(
	err error,
) bool {
	var status *plumbing.UnexpectedError
	var network net.Error
	isDenied := errors.Is(err, transport.ErrAuthorizationFailed) || errors.Is(err, transport.ErrAuthenticationRequired)
	return isDenied || errors.As(err, &status) || errors.As(err, &network)
}

func unwrapped(
	agreed *capability.List,
	answer io.Reader,
) io.Reader {
	if agreed.Supports(capability.Sideband64k) {
		return sideband.NewDemuxer(sideband.Sideband64k, answer)
	}
	if agreed.Supports(capability.Sideband) {
		return sideband.NewDemuxer(sideband.Sideband, answer)
	}
	return answer
}

func commitOf(
	offer *packp.AdvRefs,
	ref string,
) (plumbing.Hash, error) {
	if ref == "" && offer.Head != nil {
		return *offer.Head, nil
	}
	tag := plumbing.NewTagReferenceName(ref).String()
	if commit, ok := offer.Peeled[tag]; ok {
		return commit, nil
	}
	if commit, ok := offer.References[tag]; ok {
		return commit, nil
	}
	if commit, ok := offer.References[plumbing.NewBranchReferenceName(ref).String()]; ok {
		return commit, nil
	}
	if plumbing.IsHash(ref) && offer.Capabilities.Supports(capability.AllowReachableSHA1InWant) {
		return plumbing.NewHash(ref), nil
	}
	return plumbing.ZeroHash, fmt.Errorf("%w: %q", ErrNoRef, ref)
}
