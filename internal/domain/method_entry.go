package domain

import "github.com/rabbytesoftware/quiver.core/internal/domain/consent"

type MethodEntry struct {
	Name        string
	AvailableIn []ArrowState
	Consent     consent.Consent
}
