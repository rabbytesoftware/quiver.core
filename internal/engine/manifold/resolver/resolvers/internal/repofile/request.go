package repofile

import (
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"
)

func requestFor(
	offer *packp.AdvRefs,
	object plumbing.Hash,
) *packp.UploadPackRequest {
	request := packp.NewUploadPackRequestFromCapabilities(offer.Capabilities)
	request.Wants = []plumbing.Hash{object}
	return request
}

func withFiles(
	offer *packp.AdvRefs,
	commit plumbing.Hash,
) (*packp.UploadPackRequest, error) {
	request := requestFor(offer, commit)
	request.Depth = packp.DepthCommits(1)
	return request, request.Capabilities.Set(capability.Shallow)
}

func withoutFiles(
	offer *packp.AdvRefs,
	commit plumbing.Hash,
) (*packp.UploadPackRequest, error) {
	request, err := withFiles(offer, commit)
	if err != nil || !servesSingleFiles(offer.Capabilities) {
		return request, err
	}
	request.Filter = packp.FilterBlobNone()
	return request, request.Capabilities.Set(capability.Filter)
}

func servesSingleFiles(
	offered *capability.List,
) bool {
	return offered.Supports(capability.Filter) && offered.Supports(capability.AllowReachableSHA1InWant)
}
