package manifold

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type describedHost struct {
	Host
	metadata    domain.RepoMetadata
	metadataErr error
}

func (h *describedHost) lookup(
	_ domain.Namespace,
) (Host, bool) {
	return h, true
}

func (h *describedHost) RepoMetadata(
	_ context.Context,
	_ domain.Namespace,
) (domain.RepoMetadata, error) {
	return h.metadata, h.metadataErr
}

func TestRepoMetadata(
	t *testing.T,
) {
	hostErr := errors.New("host refused")
	testCases := []struct {
		name    string
		hosts   HostLookup
		want    domain.RepoMetadata
		wantErr error
	}{
		{
			name:  "answered by the host of the namespace",
			hosts: (&describedHost{metadata: domain.RepoMetadata{Stars: new(7)}}).lookup,
			want:  domain.RepoMetadata{Stars: new(7)},
		},
		{
			name:    "the host's failure is handed on",
			hosts:   (&describedHost{metadataErr: hostErr}).lookup,
			wantErr: hostErr,
		},
		{
			name:    "no host serves it",
			hosts:   func(domain.Namespace) (Host, bool) { return nil, false },
			wantErr: ErrNoHost,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m := New(time.Second, tc.hosts, time.Hour)

			got, err := m.RepoMetadata(context.Background(), "github.com/user/repo")

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, got)
		})
	}
}
