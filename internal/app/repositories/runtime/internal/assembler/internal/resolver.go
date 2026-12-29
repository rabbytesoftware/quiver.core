package assemblerinternal

import (
	"context"

	"github.com/char2cs/asynx"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Variables interface {
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
		method string,
		steps []domainStep.Step,
		userVars map[string]string,
	) (map[string]string, error)
	Preview(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
		method string,
		steps []domainStep.Step,
		userVars map[string]string,
	) (map[string]string, error)
}

type resolver struct {
	getDepArrow GetArrowFn
	axRuntime   asynx.Asynx[domainRuntime.ArrowRuntime]
	vault       vault.Vault
	nb          netbridge.Netbridge
	surfaces    SocketProvider
	os          domain.OS
	isPreview   bool
}

func NewVariables(
	getDepArrow GetArrowFn,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	v vault.Vault,
	nb netbridge.Netbridge,
	surfaces SocketProvider,
	os domain.OS,
) Variables {
	return &resolver{
		getDepArrow: getDepArrow,
		axRuntime:   axRuntime,
		vault:       v,
		nb:          nb,
		surfaces:    surfaces,
		os:          os,
	}
}
