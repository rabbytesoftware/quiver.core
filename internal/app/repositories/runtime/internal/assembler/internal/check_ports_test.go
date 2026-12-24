package assemblerinternal_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestVariables_CheckPorts(
	t *testing.T,
) {
	unreadable := errors.New("disk gone")
	backup := netbridge.PortRequest{Name: "BACKUP_PORT", Protocol: netbridge.ProtocolUDP, Preferred: 7000, Chosen: 7001}
	testCases := []struct {
		name    string
		nb      *mocks.Netbridge
		user    map[string]string
		checked []netbridge.PortRequest
		want    error
	}{
		{name: "no number is given", nb: &mocks.Netbridge{Taken: []int{25565}}, user: map[string]string{"GAME_PORT": "", "TOKEN": "x"}},
		{name: "one that can be had", nb: &mocks.Netbridge{}, user: map[string]string{"BACKUP_PORT": "7001"}, checked: []netbridge.PortRequest{backup}},
		{name: "one that can't be had", nb: &mocks.Netbridge{Taken: []int{7001}}, user: map[string]string{"BACKUP_PORT": "7001"}, checked: []netbridge.PortRequest{backup}, want: apperrors.ErrPortTaken},
		{name: "one that is no number", nb: &mocks.Netbridge{}, user: map[string]string{"BACKUP_PORT": "minecraft"}, want: apperrors.ErrInvalidConfig},
		{name: "reservations that can't be read", nb: &mocks.Netbridge{PortsErr: unreadable}, user: map[string]string{"BACKUP_PORT": "7001"}, checked: []netbridge.PortRequest{backup}, want: unreadable},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := serverArrow()
			variables := assemblerinternal.NewVariables(testGetArrow(arrow), newTestAsynxRuntimeForVars(t), nil, tc.nb, nil, domain.OSDarwinARM64)

			err := variables.CheckPorts(t.Context(), arrow.Namespace, arrow, tc.user)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.checked, tc.nb.Checked())
			assert.Empty(t, tc.nb.Requests())
		})
	}
}
