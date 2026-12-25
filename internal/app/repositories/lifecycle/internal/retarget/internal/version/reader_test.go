package version_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/version"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const nightly = domain.Namespace("github.com/user/app@nightly")

type host struct {
	newest  manifest.Fetched
	kept    *manifest.Fetched
	failing map[string]error
}

func (h *host) FetchVersion(
	context.Context,
	domain.Namespace,
) (manifest.Fetched, error) {
	return h.newest, h.failing["fetch"]
}

func (h *host) RefetchVersion(
	_ context.Context,
	ns domain.Namespace,
	release domain.Available,
) (manifest.Fetched, error) {
	return manifest.Fetched{Arrow: &domain.Arrow{Namespace: ns}, Raw: []byte("again"), Release: release}, h.failing["fetch again"]
}

func (h *host) KeepTarget(
	_ domain.Namespace,
	target manifest.Fetched,
) error {
	h.kept = &target
	return h.failing["keep"]
}

func (h *host) Target(
	_ domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	if h.kept == nil || h.kept.Release != release {
		return nil
	}
	return h.kept
}

func at(
	commit string,
) manifest.Fetched {
	return manifest.Fetched{
		Arrow: &domain.Arrow{
			Namespace: nightly, SelectorKind: domain.SelectorPointerChannel, Resolved: domain.Resolved{Ref: "nightly", Commit: commit},
		},
		Raw:     []byte(commit),
		Release: domain.Available{Ref: "nightly", Commit: commit},
	}
}

func switchJob() downloadjob.Job {
	return downloadjob.Job{
		Namespace: "github.com/user/app@stable", SwitchTo: nightly, Target: domain.Available{Ref: "nightly", Commit: "c9"},
	}
}

func TestReader_Of(
	t *testing.T,
) {
	kept := at("c9")
	tests := []struct {
		name    string
		kept    *manifest.Fetched
		newest  manifest.Fetched
		failing string
		want    manifest.Fetched
		wantErr error
	}{
		{name: "the one that was kept, without asking", kept: &kept, newest: at("c10"), want: kept},
		{name: "nothing kept, and it is still the same", newest: kept, want: kept},
		{name: "nothing kept, and it moved", newest: at("c10"), wantErr: apperrors.ErrReleaseMoved},
		{name: "nothing kept, and the host is silent", newest: kept, failing: "fetch", wantErr: assert.AnError},
		{name: "it can't be kept", newest: kept, failing: "keep", wantErr: assert.AnError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &host{newest: tt.newest, kept: tt.kept, failing: map[string]error{tt.failing: tt.wantErr}}

			got, err := version.NewReader(h, h).Of(t.Context(), switchJob())

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReader_Newest_IsKept(
	t *testing.T,
) {
	h := &host{newest: at("c10")}

	got, err := version.NewReader(h, h).Newest(t.Context(), switchJob())

	require.NoError(t, err)
	assert.Equal(t, at("c10"), got)
	assert.Equal(t, &got, h.kept)
}

func TestReader_Again_KeepsWhatTheRowFollows(
	t *testing.T,
) {
	h := &host{newest: at("c9")}

	got, err := version.NewReader(h, h).Again(t.Context(), switchJob())

	want := at("c9")
	want.Raw = []byte("again")
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, &want, h.kept)
}

func TestReader_Again_Failures(
	t *testing.T,
) {
	kept := at("c9")
	tests := []struct {
		failing string
		kept    *manifest.Fetched
	}{
		{failing: "fetch"},
		{failing: "fetch again", kept: &kept},
		{failing: "keep", kept: &kept},
	}
	for _, tt := range tests {
		t.Run(tt.failing, func(t *testing.T) {
			h := &host{newest: at("c9"), kept: tt.kept, failing: map[string]error{tt.failing: assert.AnError}}

			_, err := version.NewReader(h, h).Again(t.Context(), switchJob())

			assert.ErrorIs(t, err, assert.AnError)
		})
	}
}
