package download_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
)

func TestSizeAhead_CountsWhatIsHeldAndWhatIsMissing(
	t *testing.T,
) {
	_, url := newMirror(t, map[string][]byte{"/one": []byte("one"), "/three": []byte("three")})
	req := aheadRequest(t, nil)
	one, three := fetchStep(url+"/one", "one", ""), fetchStep(url+"/three", "three", "")
	fetchAll(t, req, one)

	size, err := stepdownload.SizeAhead(t.Context(), req, []domainstep.Step{one, three})
	require.NoError(t, err)
	both := int64(len("onethree"))
	assert.Equal(t, downloadjob.Size{Files: 2, Held: int64(len("one")), Total: &both}, size)

	size, err = stepdownload.SizeAhead(t.Context(), req, []domainstep.Step{one, fetchStep(url+"/gone", "gone", "")})
	require.NoError(t, err)
	assert.Equal(t, downloadjob.Size{Files: 2, Held: int64(len("one"))}, size)
}

func TestSizeAhead_Stopped(
	t *testing.T,
) {
	_, url := newMirror(t, map[string][]byte{"/one": []byte("one")})
	ctx, stop := context.WithCancel(t.Context())
	stop()

	_, err := stepdownload.SizeAhead(ctx, aheadRequest(t, nil), []domainstep.Step{fetchStep(url+"/one", "one", "")})

	require.ErrorIs(t, err, context.Canceled)
}
