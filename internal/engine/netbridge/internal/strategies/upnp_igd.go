package strategies

import "context"

type upnpIGD interface {
	AddPortMappingCtx(
		ctx context.Context,
		remoteHost string,
		externalPort uint16,
		protocol string,
		internalPort uint16,
		internalClient string,
		enabled bool,
		description string,
		leaseDuration uint32,
	) error
	GetSpecificPortMappingEntryCtx(
		ctx context.Context,
		remoteHost string,
		externalPort uint16,
		protocol string,
	) (internalPort uint16, internalClient string, enabled bool, description string, leaseDuration uint32, err error)
	DeletePortMappingCtx(
		ctx context.Context,
		remoteHost string,
		externalPort uint16,
		protocol string,
	) error
}
