package admission

import (
	"context"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	server      = domain.Namespace("github.com/acme/server@stable")
	maps        = domain.Namespace("github.com/acme/maps@stable")
	skins       = domain.Namespace("github.com/acme/skins@stable")
	olderServer = domain.Namespace("github.com/acme/server@v1.*")
	idle        = domain.Namespace("github.com/acme/idle@stable")
)

type family struct {
	states   map[domain.Namespace]domain.ArrowState
	rows     map[domain.Namespace]domain.Arrow
	releases []domain.Arrow
	linked   []domain.Namespace
	parents  map[domain.Namespace]domain.Namespace
	errors   map[string]error
	calls    []string
	turns    *parentturn.ParentTurn
}

func newFamily() *family {
	return &family{
		states: map[domain.Namespace]domain.ArrowState{
			server: domain.ArrowStateReady,
			maps:   domain.ArrowStateReady,
			skins:  domain.ArrowStateOutdated,
			idle:   domain.ArrowStateAbsent,
		},
		linked: []domain.Namespace{idle, maps, skins},
		errors: map[string]error{},
		rows:   map[domain.Namespace]domain.Arrow{},
		turns:  parentturn.New(nil, nil),
	}
}

func (f *family) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	row, found := f.rows[ns]
	if !found {
		return nil, apperrors.ErrNotFound
	}
	return &row, nil
}

func (f *family) ParentVersions(
	_ context.Context,
	parent domain.Namespace,
) (versions []domain.Arrow, err error) {
	for _, ns := range []domain.Namespace{server, olderServer} {
		if ns.BareNamespace() != parent {
			continue
		}
		version := f.rows[ns]
		version.Namespace = ns
		versions = append(versions, version)
	}
	return versions, f.errors["versions"]
}

func (f *family) LinkExtension(
	_ context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	return f.record("link " + extension.String() + " to " + parent.String())
}

func (f *family) UnlinkExtension(
	_ context.Context,
	extension domain.Namespace,
) error {
	return f.record("unlink " + extension.String())
}

func (f *family) ExtensionsOf(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return f.linked, f.errors["extensions"]
}

func (f *family) ParentOf(
	_ context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	parent, linked = f.parents[extension]
	return parent, linked, f.errors["parent"]
}

func (f *family) NewestAccepted(
	_ context.Context,
	ns domain.Namespace,
	accepts func(extension domain.Arrow) bool,
) (*domain.Arrow, error) {
	if err := f.record("walk the releases of " + ns.String()); err != nil {
		return nil, err
	}
	for _, release := range f.releases {
		if accepts(release) {
			return &release, nil
		}
	}
	return nil, nil
}

func (f *family) GetState(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	return f.states[ns], f.errors["state"]
}

func (f *family) record(
	call string,
) error {
	f.calls = append(f.calls, call)
	return f.errors[call]
}

func (f *family) admission() *Admission {
	return New(f, f, f, f.turns, domain.OSLinuxAMD64)
}
