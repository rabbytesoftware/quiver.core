package errors

import (
	"io/fs"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFileError_Describe(
	t *testing.T,
) {
	const url = "https://example.com/tool.zip"
	testCases := []struct {
		name         string
		err          error
		wantCode     string
		wantSentence string
	}{
		{
			"the network",
			NewFileError(ErrDownloadFailed, url, assert.AnError),
			"download_failed", "a file could not be downloaded",
		},
		{
			"a full disk",
			NewFileError(ErrDownloadFailed, url, &fs.PathError{Op: "write", Path: "/held/file", Err: syscall.ENOSPC}),
			"download_failed", "a file could not be downloaded: no space left on device",
		},
		{
			"a checksum",
			NewFileError(ErrChecksumMismatch, url, assert.AnError),
			"checksum_mismatch", "a file is not the one the manifest names",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			code, sentence, detail := Describe(tc.err)

			assert.Equal(t, tc.wantCode, code)
			assert.Equal(t, tc.wantSentence, sentence)
			assert.Equal(t, map[string]any{"url": url}, detail)
		})
	}
}

func TestFileError_KeepsItsReasonAndItsCause(
	t *testing.T,
) {
	err := NewFileError(ErrDownloadFailed, "https://example.com/tool.zip", assert.AnError)

	assert.ErrorIs(t, err, ErrDownloadFailed)
	assert.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, "a file could not be downloaded: https://example.com/tool.zip: "+assert.AnError.Error(), err.Error())
}
