package usecases

import (
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/parentage"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/rowremoval"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Container struct {
	Arrow      ArrowUsecase
	Runtime    RuntimeUsecase
	Download   DownloadUsecase
	Output     OutputUsecase
	Collection CollectionUsecase
	Search     SearchUsecase
	Discovery  DiscoveryUsecase
	Config     ConfigUsecase
	Auth       AuthUsecase
	Path       PathUsecase
	System     SystemUsecase
	Home       HomeUsecase
}

func New(
	repos *repositories.Container,
	m manifold.Manifold,
	v vault.Vault,
	w wizardPkg.Wizard,
	system SystemUsecase,
) (*Container, error) {
	pairingCodeTTL, err := time.ParseDuration(config.GetAuth().PairingCodeTTL)
	if err != nil {
		return nil, fmt.Errorf("usecases: parse auth.pairing_code_ttl: %w", err)
	}
	runtimeUC := NewRuntimeUsecase(
		repos.Arrow,
		repos.Runtime,
		repos.Lifecycle,
	)
	arrowUC := NewArrowUsecase(
		repos.Arrow,
		repos.Graph,
		repos.Runtime,
		repos.Lifecycle,
		rowremoval.New(repos.Arrow, repos.Graph, repos.Runtime, repos.Lifecycle),
		parentage.New(repos.Graph),
	)
	quiverUC := NewCollectionUsecase(
		repos.Collection,
		repos.Arrow,
		m,
		v,
	)
	searchUC := NewSearchUsecase(
		repos.Arrow,
		v,
		repos.Collection,
	)

	var discoveryUC DiscoveryUsecase
	if repos.Discovery != nil {
		discoveryUC = NewDiscoveryUsecase(repos.Discovery)
	}

	var homeUC HomeUsecase
	if repos.Recommendation != nil {
		homeUC = NewHomeUsecase(repos.Recommendation)
	}

	return &Container{
		Arrow:      arrowUC,
		Runtime:    runtimeUC,
		Download:   NewDownloadUsecase(repos.Downloads, repos.Lifecycle, repos.JobMover),
		Output:     NewOutputUsecase(runtimeUC, repos.Runtime),
		Collection: quiverUC,
		Search:     searchUC,
		Discovery:  discoveryUC,
		Config:     NewConfigUsecase(repos.Config),
		Auth:       NewAuthUsecase(repos.PairingCode, repos.Device, pairingCodeTTL),
		Path:       NewPathUsecase(w),
		System:     system,
		Home:       homeUC,
	}, nil
}
