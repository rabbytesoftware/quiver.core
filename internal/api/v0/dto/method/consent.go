package method

import "github.com/rabbytesoftware/quiver.core/internal/domain/consent"

type ConsentDTO struct {
	Required    bool                   `json:"required" yaml:"required"`
	Permissions []ConsentPermissionDTO `json:"permissions" yaml:"permissions"`
}

func consentFrom(
	asked consent.Consent,
) ConsentDTO {
	permissions := make([]ConsentPermissionDTO, len(asked.Permissions))
	for i, permission := range asked.Permissions {
		permissions[i] = consentPermissionFrom(permission)
	}
	return ConsentDTO{Required: asked.Required, Permissions: permissions}
}
