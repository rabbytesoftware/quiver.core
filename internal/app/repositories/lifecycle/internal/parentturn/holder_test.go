package parentturn

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	server = domain.Namespace("github.com/acme/server@stable")
	older  = domain.Namespace("github.com/acme/server@v1.*")
	maps   = domain.Namespace("github.com/acme/maps@stable")
)

func updating(
	arrow domain.Namespace,
	parent domain.Namespace,
) Holder {
	return Holder{Arrow: arrow, Doing: domain.ArrowStateUpdating, JobID: "u", Extended: parent.BareNamespace(), Parent: parent}
}

func TestHolder_IsHinderedBy(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		one   Holder
		other Holder
		want  bool
	}{
		{"two jobs", updating(maps, server), updating(older, ""), true},
		{"two uninstalls of one version", leaving(server, nil), leaving(server, nil), true},
		{"uninstalls of two versions", leaving(server, nil), leaving(older, nil), false},
		{"an uninstall and the update of its version", leaving(server, nil), updating(server, ""), true},
		{"an uninstall and the update of another version", leaving(server, nil), updating(older, ""), false},
		{"an uninstall and a job of its extension", leaving(server, nil), updating(maps, server), true},
		{"an uninstall and a job of one that joined it meanwhile", leaving(server, []domain.Namespace{maps}), updating(maps, older), true},
		{"an uninstall and a job of an extension of another version", leaving(server, nil), updating(maps, older), false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.one.isHinderedBy(tc.other))
			assert.Equal(t, tc.want, tc.other.isHinderedBy(tc.one))
		})
	}
}

func TestHolder_Family(
	t *testing.T,
) {
	assert.Equal(t, server.BareNamespace(), updating(maps, server).family())
	assert.Equal(t, server.BareNamespace(), leaving(server, nil).family())
}
