package ports_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

func TestPortAllocation_WrittenByAnEarlierVersion_StillReads(
	t *testing.T,
) {
	var alloc ports.PortAllocation

	err := json.Unmarshal([]byte(`{"Port":8080,"Protocol":"tcp","OwnerKey":"owner-1","Forwarded":true}`), &alloc)

	require.NoError(t, err)
	assert.Equal(t, ports.PortAllocation{Port: 8080, Protocol: netbridge.ProtocolTCP, OwnerKey: "owner-1"}, alloc)
}
