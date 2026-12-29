package versioncheck_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/versioncheck"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestCheckInstalledVersions_AnEarlierDraft_IsRenewed(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		generator string
		failure   error
		want      string
		asked     int
	}{
		{name: "an earlier draft", generator: "fletcher/1", want: "Zen Browser", asked: 1},
		{name: "a draft by the rules of now", generator: "fletcher/2", want: "desktop"},
		{name: "a host that fails", generator: "fletcher/1", failure: assert.AnError, want: "desktop", asked: 1},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			b := newStarBench(t, arrowcmds.AddArrow{
				Namespace: stable,
				ArrowMeta: domain.ArrowMeta{Name: "desktop", Generator: &domain.ArrowGenerator{Name: tc.generator}},
				Resolved:  domain.Resolved{Ref: "v1.0.0", Commit: "c100"},
			})
			asked := 0
			reader := &mocks.Manifold{ResolveArrowAtCommitFn: func(context.Context, domain.Namespace, string, string) (*domain.Arrow, []byte, string, error) {
				asked++
				return &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Zen Browser"}}, []byte("raw"), "ARROW.md", tc.failure
			}}
			rows := withInstalled(b.store(), stable)
			badge := versioncheck.NewBadge(b.axArrow, nil)
			advancer := advance.New(rows, b.axArrow, &mocks.Vault{}, reader, nil, badge.Sync)

			versioncheck.New(rows, b.axArrow, advancer, badge, reader).CheckInstalledVersions(context.Background())

			require.Equal(t, tc.asked, asked)
			assert.Equal(t, tc.want, b.row(stable).Name)
		})
	}
}
