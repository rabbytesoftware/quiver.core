package keeping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
	rows    []domain.Arrow
	errors  map[string]error
	calls   []string
	kept    map[domain.Namespace][]domain.Namespace

	dependents []domain.Namespace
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

func (f *family) GetRuntime(
	_ context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return &domainRuntime.ArrowRuntime{
		Ref: ns, State: f.states[ns], PendingDepSync: &domainRuntime.DepSyncInfo{KeptDeps: f.kept[ns]},
	}, f.errors["runtime"]
}

func (f *family) ListRows(
	context.Context,
) (rows []domain.Namespace, err error) {
	for _, ns := range []domain.Namespace{server, maps, idle} {
		if _, isThere := f.states[ns]; !isThere {
			continue
		}
		rows = append(rows, ns)
	}
	return rows, f.errors["rows"]
}

func (f *family) ListRepository(
	context.Context,
	domain.Namespace,
) ([]domain.Arrow, error) {
	return f.rows, f.errors["versions"]
}

func (f *family) GetDependents(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return f.dependents, f.errors["dependents"]
}

func (f *family) GetVersionDependents(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return f.dependents, f.errors["dependents"]
}

func (f *family) record(
	call string,
) error {
	f.calls = append(f.calls, call)
	return f.errors[call]
}

func (f *family) keeping() *Keeping {
	return New(Sources{Marker: f, States: f, Kinship: f, Library: f, Rows: f, Table: f, HasJob: f.hasJob}, domain.OSLinuxAMD64)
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
