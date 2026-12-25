package keeping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	server = domain.Namespace("github.com/acme/server@stable")
	maps   = domain.Namespace("github.com/acme/maps@stable")
	idle   = domain.Namespace("github.com/acme/idle@stable")
)

type family struct {
	states  map[domain.Namespace]domain.ArrowState
	linked  []domain.Namespace
	parents map[domain.Namespace]domain.Namespace
	jobs    map[domain.Namespace]bool
	needs   []domain.Namespace
	rows    []domain.Arrow
	errors  map[string]error
	calls   []string
}

func newFamily() *family {
	return &family{
		states: map[domain.Namespace]domain.ArrowState{
			server: domain.ArrowStateReady,
			maps:   domain.ArrowStateReady,
			idle:   domain.ArrowStateAbsent,
		},
		linked: []domain.Namespace{idle, maps},
		errors: map[string]error{},
	}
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

func (f *family) hasJob(
	_ context.Context,
	ns domain.Namespace,
) (bool, error) {
	return f.jobs[ns], f.errors["job"]
}

func (f *family) MarkUserInstalled(
	_ context.Context,
	ns domain.Namespace,
) error {
	return f.record("want " + ns.String())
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

func (f *family) keeping() *Keeping {
	return New(Sources{Marker: f, States: f, Kinship: f, Needs: f, Library: f, HasJob: f.hasJob}, domain.OSLinuxAMD64)
}

func (f *family) GetDependents(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return f.needs, f.errors["needs"]
}

func (f *family) List(
	context.Context,
	*bool,
) (views []models.ArrowView, err error) {
	for _, row := range f.rows {
		views = append(views, models.ArrowView{Versions: []models.VersionView{{Namespace: row.Namespace, Metadata: row}}})
	}
	return views, f.errors["library"]
}
