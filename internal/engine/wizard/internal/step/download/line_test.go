package download_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
)

func TestHandler_Execute_TwoFetchesOfOneFile_WaitForEachOtherOnce(
	t *testing.T,
) {
	asked, letGo := make(chan struct{}, 2), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		asked <- struct{}{}
		<-letGo
		_, _ = w.Write([]byte(release))
	}))
	t.Cleanup(server.Close)
	dst := filepath.Join(t.TempDir(), "shared")
	step := domainstep.NewFetchStep("fetch", server.URL, dst, digestOf(release), "", true)
	line := fns.NewLine()
	h := stepdownload.NewHandler(line)
	events, ended := make(chan models.Event, 100), make(chan error, 2)
	fetch := func(owner string) {
		ended <- h.Execute(context.Background(), wizstep.Request{
			NSKey: owner, OSArch: domain.OSLinuxAMD64, Emit: func(ev models.Event) { events <- ev },
		}, step)
	}
	go fetch("a")
	<-asked
	go fetch("b")
	waiting := <-events

	turn, _ := line.TurnOf("b")
	close(letGo)

	assert.Equal(t, models.Event{Kind: models.EventKindStepProgress}, waiting)
	assert.Equal(t, fns.Turn{State: "waiting", Place: 1}, turn)
	require.NoError(t, <-ended)
	require.NoError(t, <-ended)
	written, err := os.ReadFile(dst)
	require.NoError(t, err)
	assert.Equal(t, release, string(written))
	assert.Equal(t, []string{"shared"}, namesIn(t, filepath.Dir(dst)))
	for _, owner := range []string{"a", "b"} {
		_, isInLine := line.TurnOf(owner)
		assert.False(t, isInLine, owner)
	}
}
