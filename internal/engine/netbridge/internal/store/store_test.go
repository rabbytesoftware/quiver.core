package store

import (
	"context"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

func TestNewPortMemory_ReturnsPortStore(
	t *testing.T,
) {
	rm := NewPortMemory()
	assert.NotNil(t, rm)
}

func TestPortStore_Save_FindByKey(
	t *testing.T,
) {
	rm := NewPortMemory()
	alloc := ports.PortAllocation{
		Port:     8080,
		Protocol: netbridge.ProtocolTCP,
		OwnerKey: "owner-1",
	}

	err := rm.Save(context.Background(), alloc)
	require.NoError(t, err)

	found, err := rm.FindByKey(context.Background(), 8080)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, alloc, *found)
}

func TestPortStore_FindByPort(
	t *testing.T,
) {
	rm := NewPortMemory()
	alloc := ports.PortAllocation{
		Port:     8080,
		Protocol: netbridge.ProtocolUDP,
		OwnerKey: "owner-2",
		Name:     "GAME_PORT", Open: true,
	}

	err := rm.Save(context.Background(), alloc)
	require.NoError(t, err)

	found, err := rm.FindByPort(context.Background(), 8080)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, alloc, *found)
}

func TestPortStore_FindByOwner(
	t *testing.T,
) {
	rm := NewPortMemory()
	alloc1 := ports.PortAllocation{Port: 8080, OwnerKey: "owner-1"}
	alloc2 := ports.PortAllocation{Port: 8081, OwnerKey: "owner-1"}
	alloc3 := ports.PortAllocation{Port: 8082, OwnerKey: "owner-2"}

	require.NoError(t, rm.Save(context.Background(), alloc1))
	require.NoError(t, rm.Save(context.Background(), alloc2))
	require.NoError(t, rm.Save(context.Background(), alloc3))

	results, err := rm.FindByOwner(context.Background(), "owner-1")
	require.NoError(t, err)
	assert.Len(t, results, 2)
}

func TestPortStore_Delete(
	t *testing.T,
) {
	rm := NewPortMemory()
	alloc := ports.PortAllocation{Port: 8080, OwnerKey: "owner-1"}

	require.NoError(t, rm.Save(context.Background(), alloc))
	require.NoError(t, rm.Delete(context.Background(), 8080))

	found, err := rm.FindByKey(context.Background(), 8080)
	require.NoError(t, err)
	assert.Nil(t, found)
}

func TestPortStore_FindAll(
	t *testing.T,
) {
	rm := NewPortMemory()
	alloc1 := ports.PortAllocation{Port: 8080, OwnerKey: "owner-1"}
	alloc2 := ports.PortAllocation{Port: 8081, OwnerKey: "owner-2"}

	require.NoError(t, rm.Save(context.Background(), alloc1))
	require.NoError(t, rm.Save(context.Background(), alloc2))

	results, err := rm.FindAll(context.Background())
	require.NoError(t, err)
	assert.Len(t, results, 2)
}

func TestNewPortSQLite(
	t *testing.T,
) {
	rm, err := NewPortSQLite(":memory:")
	require.NoError(t, err)
	assert.NotNil(t, rm)
}

func TestPortStore_SQLite_Save_FindByKey(
	t *testing.T,
) {
	rm, err := NewPortSQLite(":memory:")
	require.NoError(t, err)

	alloc := ports.PortAllocation{
		Port:     9999,
		Protocol: netbridge.ProtocolTCP,
		OwnerKey: "owner-sqlite",
		Name:     "GAME_PORT", Open: true,
	}

	err = rm.Save(context.Background(), alloc)
	require.NoError(t, err)

	found, err := rm.FindByKey(context.Background(), 9999)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, alloc, *found)
}

func TestPortStore_SQLite_FindByOwner(
	t *testing.T,
) {
	rm, err := NewPortSQLite(":memory:")
	require.NoError(t, err)

	alloc1 := ports.PortAllocation{Port: 9000, OwnerKey: "sqlite-owner"}
	alloc2 := ports.PortAllocation{Port: 9001, OwnerKey: "sqlite-owner"}
	alloc3 := ports.PortAllocation{Port: 9002, OwnerKey: "other-owner"}

	require.NoError(t, rm.Save(context.Background(), alloc1))
	require.NoError(t, rm.Save(context.Background(), alloc2))
	require.NoError(t, rm.Save(context.Background(), alloc3))

	results, err := rm.FindByOwner(context.Background(), "sqlite-owner")
	require.NoError(t, err)
	assert.Len(t, results, 2)
}

func TestNewPortSQLite_InvalidPath(
	t *testing.T,
) {
	_, err := NewPortSQLite("/invalid/path/that/does/not/exist/db.db")
	assert.Error(t, err)
}

func TestPortStore_Close_Memory_ReturnsNil(
	t *testing.T,
) {
	rm := NewPortMemory()

	assert.NoError(t, rm.Close())
}

func TestPortStore_Close_SQLite_ReleasesHandle(
	t *testing.T,
) {
	rm, err := NewPortSQLite(":memory:")
	require.NoError(t, err)

	require.NoError(t, rm.Close())

	_, err = rm.FindAll(context.Background())
	assert.Error(t, err, "a closed port store must refuse further reads")
}

func TestPortStore_FindByName(
	t *testing.T,
) {
	game := ports.PortAllocation{Port: 8080, OwnerKey: "owner-1", Name: "GAME_PORT"}
	admin := ports.PortAllocation{Port: 8081, OwnerKey: "owner-1", Name: "ADMIN_PORT"}
	other := ports.PortAllocation{Port: 8082, OwnerKey: "owner-2", Name: "OTHER_PORT"}
	rm := NewPortMemory()
	for _, alloc := range []ports.PortAllocation{game, admin, other} {
		require.NoError(t, rm.Save(context.Background(), alloc))
	}

	found, err := rm.FindByName(context.Background(), "owner-1", "ADMIN_PORT")
	require.NoError(t, err)
	assert.Equal(t, &admin, found)

	found, err = rm.FindByName(context.Background(), "owner-1", "OTHER_PORT")
	require.NoError(t, err)
	assert.Nil(t, found)
}

func TestPortStore_FindByName_ReadFailure(
	t *testing.T,
) {
	rm, err := NewPortSQLite(":memory:")
	require.NoError(t, err)
	require.NoError(t, rm.Close())

	_, err = rm.FindByName(context.Background(), "owner-1", "GAME_PORT")

	require.Error(t, err)
}
