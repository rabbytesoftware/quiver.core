package download_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
)

func TestFetchError_SaysWhatWentWrong(
	t *testing.T,
) {
	reason := errors.New("HTTP 404")
	failed := &stepdownload.FetchError{URL: "https://example.com/tool", Err: reason}

	assert.Equal(t, "HTTP 404", failed.Error())
	assert.ErrorIs(t, failed, reason)
}
