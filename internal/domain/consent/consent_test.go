package consent_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/consent"
)

func TestFor(
	t *testing.T,
) {
	internet := []consent.Permission{{
		Type:  consent.PermissionTypeInternet,
		Arrow: "github.com/acme/game@stable",
		Ports: []string{"GAME_PORT"},
	}}

	assert.Equal(t, consent.Consent{Required: true, Permissions: internet}, consent.For(internet))
	assert.Equal(t, consent.Consent{}, consent.For(nil))
}
