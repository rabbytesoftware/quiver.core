package logger

import (
	"bytes"
	"io"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

type refusing struct {
	err error
}

func (r refusing) Write(
	_ []byte,
) (int, error) {
	return 0, r.err
}

func TestTee_OneThatFailsDoesNotSilenceTheOther(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		with func(
			kept io.Writer,
			lost io.Writer,
		) []io.Writer
	}{
		{name: "nobody reads stdout", err: syscall.EPIPE, with: lostFirst},
		{name: "the disk is full", err: syscall.ENOSPC, with: keptFirst},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			var kept bytes.Buffer
			out := &tee{outputs: tc.with(&kept, refusing{err: tc.err})}

			_, first := out.Write([]byte("one\n"))
			_, second := out.Write([]byte("two\n"))

			assert.Equal(t, "one\ntwo\n", kept.String())
			assert.ErrorIs(t, first, tc.err)
			assert.ErrorIs(t, second, tc.err)
		})
	}
}

func lostFirst(
	kept io.Writer,
	lost io.Writer,
) []io.Writer {
	return []io.Writer{lost, kept}
}

func keptFirst(
	kept io.Writer,
	lost io.Writer,
) []io.Writer {
	return []io.Writer{kept, lost}
}
