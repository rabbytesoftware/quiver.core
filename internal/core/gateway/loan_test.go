package gateway_test

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoan_ReturningItEndsAnAcceptThatWaits(
	t *testing.T,
) {
	lent := newLender(t).Lend()
	ended := make(chan error, 1)
	go func() {
		_, err := lent.Accept()
		ended <- err
	}()

	require.NoError(t, lent.Close())

	assert.ErrorIs(t, <-ended, net.ErrClosed)
}
