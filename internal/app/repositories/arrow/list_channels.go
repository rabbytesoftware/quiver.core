package arrow

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *arrowService) ListChannels(
	ctx context.Context,
	ns domain.Namespace,
) ([]models.ChannelInfo, error) {
	channels, held := s.store.HeldChannels(ctx, ns)
	var err error
	if !held {
		channels, err = s.manifold.ListChannels(ctx, ns)
	}
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	out := make([]models.ChannelInfo, 0, len(channels))
	for _, c := range channels {
		out = append(out, models.ChannelInfo{
			Name:    c.Name,
			Kind:    c.Kind,
			Latest:  c.Latest,
			Count:   c.Count,
			Members: c.Members,
		})
	}
	return out, nil
}
