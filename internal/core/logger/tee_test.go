package logger

import (
	"bytes"
	"errors"
	"io"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type output struct {
	bytes.Buffer
	err   error
	ended int
}

func (o *output) Write(
	line []byte,
) (int, error) {
	if o.err != nil {
		return 0, o.err
	}
	return o.Buffer.Write(line)
}

func (o *output) Close() error {
	o.ended++
	return o.err
}

func TestTee_OneThatFailsDoesNotSilenceTheOther(
	t *testing.T,
) {
	kept := &output{}
	testCases := []struct {
		name    string
		err     error
		outputs func(
			kept io.WriteCloser,
			lost io.WriteCloser,
		) []io.WriteCloser
	}{
		{name: "nobody reads stdout", err: syscall.EPIPE, outputs: lostFirst},
		{name: "the disk is full", err: syscall.ENOSPC, outputs: keptFirst},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			kept.Reset()
			out := &tee{outputs: tc.outputs(kept, &output{err: tc.err})}

			_, first := out.Write([]byte("one\n"))
			_, second := out.Write([]byte("two\n"))

			assert.Equal(t, "one\ntwo\n", kept.String())
			assert.ErrorIs(t, first, tc.err)
			assert.ErrorIs(t, second, tc.err)
		})
	}
}

func TestTee_Close(
	t *testing.T,
) {
	refused := errors.New("refused")
	broken, whole := &output{err: refused}, &output{}
	out := &tee{outputs: []io.WriteCloser{broken, whole}}

	err := out.Close()
	written, late := out.Write([]byte("late\n"))

	require.ErrorIs(t, err, refused)
	require.NoError(t, late)
	assert.Equal(t, 5, written)
	assert.Empty(t, whole.String())
	assert.Equal(t, []int{1, 1}, []int{broken.ended, whole.ended})
}

func lostFirst(
	kept io.WriteCloser,
	lost io.WriteCloser,
) []io.WriteCloser {
	return []io.WriteCloser{lost, kept}
}

func keptFirst(
	kept io.WriteCloser,
	lost io.WriteCloser,
) []io.WriteCloser {
	return []io.WriteCloser{kept, lost}
}
