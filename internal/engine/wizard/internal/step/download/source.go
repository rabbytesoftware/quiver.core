package download

import (
	"context"
	"fmt"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

type source struct {
	url              string
	checksum         string
	declaredChecksum string
}

func sourceOf(
	req wizstep.Request,
	s domainstep.FetchStep,
) source {
	declared := s.Checksum.Resolve(req.OSArch.String())
	return source{
		url:              req.Expand(s.URL.Resolve(req.OSArch.String())),
		checksum:         req.Expand(declared),
		declaredChecksum: declared,
	}
}

func (s source) known() bool {
	return !isUnresolved(s.url) && !isUnresolved(s.checksum) && !s.lostItsChecksum()
}

func (s source) lostItsChecksum() bool {
	return s.checksum == "" && isUnresolved(s.declaredChecksum)
}

func (s source) heldIn(
	folder string,
) heldFile {
	return heldFile{folder: folder, owner: ownerOf(folder), url: s.url, checksum: s.checksum}
}

func (s source) verify(
	ctx context.Context,
	file string,
) error {
	if s.lostItsChecksum() {
		return fmt.Errorf("download: checksum: %q: %w", s.declaredChecksum, ErrChecksumUnresolved)
	}
	if s.checksum == "" {
		return nil
	}
	return verifyChecksum(ctx, file, s.checksum, s.url)
}
