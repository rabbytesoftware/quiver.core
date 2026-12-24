package door_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/door"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestDoor_IsOpenUntilSomebodyGuardsIt(
	t *testing.T,
) {
	entrance := door.New()

	leave, err := entrance.Enter("add", "github.com/user/app@stable")
	require.NoError(t, err)
	leave()

	asked := []string{}
	entrance.GuardNames(func(
		op string,
		ns domain.Namespace,
	) (func(), error) {
		asked = append(asked, op+" "+ns.String())
		return nil, assert.AnError
	})

	_, err = entrance.Enter("add", "github.com/user/app@stable")
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []string{"add github.com/user/app@stable"}, asked)
}
