package parentturn

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestHold_Follow(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		by    Holder
		want  Holder
		woken bool
	}{
		{"the job of the extension", updating(maps, server), Holder{
			Arrow: maps, Doing: domain.ArrowStateUpdating, JobID: "u", Extended: server.BareNamespace(), Parent: older,
		}, true},
		{"a job of another arrow", updating(server, ""), updating(server, ""), false},
		{"the uninstall of the former parent", leaving(server, []domain.Namespace{maps}), leaving(server, []domain.Namespace{}), false},
		{"the uninstall of the new parent", leaving(older, []domain.Namespace{maps}), leaving(older, []domain.Namespace{maps}), false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			before := make(chan struct{})
			held := &hold{by: tc.by, over: before}

			held.follow(maps, older)

			assert.Equal(t, tc.want, held.by)
			assert.Equal(t, tc.woken, held.over != before)
		})
	}
}
