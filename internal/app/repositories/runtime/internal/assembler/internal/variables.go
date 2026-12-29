package assemblerinternal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/methodports"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/domain/stepreferences"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

// GetArrowFn fetches the current state of an arrow aggregate by namespace.
type GetArrowFn func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error)

// SocketProvider hands out the unix socket address an arrow serves its
// interface on.
type SocketProvider interface {
	Prepare(
		ns domain.Namespace,
	) (string, error)
}

// provisionSocket asks surfaces for the interface socket address. A path that
// is too long is the user's own home being too deep, so it is reported as a
// configuration problem naming the path, not as an internal error.
func provisionSocket(ns domain.Namespace, surfaces SocketProvider) (string, error) {
	socket, err := surfaces.Prepare(ns)
	if errors.Is(err, surface.ErrPathTooLong) {
		return "", fmt.Errorf("%w: provision interface socket: %w", apperrors.ErrInvalidConfig, err)
	}
	if err != nil {
		return "", fmt.Errorf("provision interface socket: %w", err)
	}
	return socket, nil
}

func (r *resolver) Resolve(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	method string,
	steps []domainStep.Step,
	userVars map[string]string,
) (map[string]string, error) {
	vars, err := builtIns(ctx, ns, arrow, r.os, r.vault)
	if err != nil {
		return nil, err
	}
	err = r.addSocket(ns, steps, vars)
	if err != nil {
		return nil, err
	}
	r.addDependencies(ctx, arrow, vars)
	addDefaults(arrow, vars)
	err = r.addAnswersAndPorts(ctx, ns, arrow, method, userVars, vars)
	if err != nil {
		return nil, err
	}
	err = requireReferenced(arrow, steps, vars)
	if err != nil {
		return nil, err
	}
	return vars, nil
}

func (r *resolver) addSocket(
	ns domain.Namespace,
	steps []domainStep.Step,
	vars map[string]string,
) error {
	if r.surfaces == nil || !hasListenUI(steps) {
		return nil
	}
	socket, err := provisionSocket(ns, r.surfaces)
	if err != nil {
		return err
	}
	vars[domain.VarArrowUIListen] = socket
	return nil
}

func (r *resolver) addDependencies(
	ctx context.Context,
	arrow *domain.Arrow,
	vars map[string]string,
) {
	target := arrow.Targets[r.os]
	for _, edge := range slices.Concat(target.Tools, target.Services) {
		r.addDependency(ctx, edge.Namespace, vars)
	}
}

func (r *resolver) addDependency(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) {
	dependency, err := r.getDepArrow(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) {
		return
	}
	if err != nil {
		slog.WarnContext(ctx, "resolveVariables: unexpected error fetching dep", "dep", ns.BareNamespace(), "err", err)
		return
	}
	target, isCovered := dependency.Targets[r.os]
	if !isCovered {
		return
	}
	scope := ns.BareNamespace().String() + "."
	r.addInstallPath(ctx, dependency.Namespace, scope, vars)
	addExports(target.Exports, scope, vars)
}

func (r *resolver) addInstallPath(
	ctx context.Context,
	ns domain.Namespace,
	scope string,
	vars map[string]string,
) {
	if r.vault == nil {
		return
	}
	workdir, err := r.vault.WorkDir(ctx, ns)
	if err != nil {
		return
	}
	vars[scope+domain.VarInstallPath] = workdir
}

func addExports(
	exports map[string]string,
	scope string,
	vars map[string]string,
) {
	installPath := vars[scope+domain.VarInstallPath]
	for name, value := range exports {
		if strings.HasPrefix(value, "./") && installPath != "" {
			value = filepath.Join(installPath, value)
		}
		vars[scope+name] = value
	}
}

func addDefaults(
	arrow *domain.Arrow,
	vars map[string]string,
) {
	for _, declared := range arrow.Variables {
		if declared.Default != "" {
			vars[declared.Name] = declared.Default
		}
	}
}

func (r *resolver) addAnswersAndPorts(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	method string,
	userVars map[string]string,
	vars map[string]string,
) error {
	runtime, err := r.runtimeOf(ctx, ns)
	if err != nil {
		return err
	}
	var stored map[string]string
	if runtime.LastReturn != nil {
		stored = carryForward(arrow, runtime.LastReturn.Variables)
	}
	chosen := make(map[string]string, len(userVars))
	applyUserVars(chosen, userVars)
	order := methodports.PortOrder(*arrow, arrow.Targets[r.os], method, runtime)
	order.Owner, order.Chosen, order.Stored = ns.String(), chosen, stored
	ports, err := r.portNumbers(ctx, order)
	if err != nil {
		return apperrors.FromPorts(err)
	}
	maps.Copy(vars, withoutPorts(arrow, stored))
	maps.Copy(vars, withoutPorts(arrow, chosen))
	maps.Copy(vars, ports)
	return nil
}

func (r *resolver) portNumbers(
	ctx context.Context,
	order netbridge.PortOrder,
) (map[string]string, error) {
	if len(order.Declared) == 0 {
		return nil, nil
	}
	if r.isPreview {
		return r.nb.Preview(ctx, order)
	}
	return r.nb.Reserve(ctx, order)
}

func withoutPorts(
	arrow *domain.Arrow,
	vars map[string]string,
) map[string]string {
	others := maps.Clone(vars)
	for _, port := range arrow.Netbridge {
		delete(others, port.Name)
	}
	return others
}

func (r *resolver) runtimeOf(
	ctx context.Context,
	ns domain.Namespace,
) (domainRuntime.ArrowRuntime, error) {
	runtime, err := r.axRuntime.Get(ctx, ns.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return domainRuntime.ArrowRuntime{}, nil
	}
	if err != nil {
		return domainRuntime.ArrowRuntime{}, fmt.Errorf("resolve variables: read the arrow's runs: %w", err)
	}
	return runtime, nil
}

// builtIns computes the variables every run gets: its workdir, identity,
// platform and ${REF}.
func builtIns(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	os domain.OS,
	v vault.Vault,
) (map[string]string, error) {
	vars := make(map[string]string)
	if v != nil {
		workdir, err := v.WorkDir(ctx, ns)
		if err != nil {
			return nil, WorkDirError(ns, err)
		}
		vars[domain.VarInstallPath] = workdir
		vars[domain.VarWorkdir] = workdir
	}
	vars[domain.VarArrowNamespace] = ns.String()
	vars[domain.VarPlatform] = os.String()
	vars[domain.VarRef] = arrow.Resolved.RefOr(ns.Ref())
	return vars, nil
}

func hasListenUI(
	steps []domainStep.Step,
) bool {
	for _, s := range steps {
		if run, ok := s.(domainStep.RunStep); ok && run.UI != nil && run.UI.Listens() {
			return true
		}
	}
	return false
}

// carryForward filters a previous execution's variables down to the ones
// this execution may inherit: answers, never facts. A built-in (${REF},
// ${WORKDIR}, ...) or a dependency's value (<namespace>.<name>) is computed
// for this run: a row advanced since, or a failed update's target left in the
// previous run, must never lend its ${REF} to another release's steps. A
// variable declared without a default is never inherited either, since a
// remembered answer would silently satisfy the per-execution requirement
// requireReferenced enforces without anyone being asked -- e.g. a second
// update naming neither ${QUIVER_RELEASE_ASSET_URL} nor
// ${QUIVER_RELEASE_CHECKSUM} would re-install the previous, possibly wrong,
// build instead of failing loudly.
func carryForward(
	arrow *domain.Arrow,
	stored map[string]string,
) map[string]string {
	required := make(map[string]struct{}, len(arrow.Variables))
	for _, declared := range arrow.Variables {
		if declared.Default == "" {
			required[declared.Name] = struct{}{}
		}
	}

	carried := make(map[string]string, len(stored))
	for name, value := range stored {
		if _, isRequired := required[name]; isRequired || isComputed(name) {
			continue
		}
		carried[name] = value
	}
	return carried
}

// isComputed reports whether name is a value Quiver derives for each run: a
// built-in, or a dependency's value, scoped by the dependency's namespace.
func isComputed(
	name string,
) bool {
	return domain.IsReservedVariable(name) || strings.Contains(name, "/")
}

// requireReferenced refuses an execution missing a variable its own steps
// are about to expand. The scope is the method being run, not the arrow:
// demanding every declared no-default variable on every execution once made
// quiver.desktop's uninstall and update buttons unreachable, since neither
// sends the release asset URL the arrow declares but that method never reads.
func requireReferenced(
	arrow *domain.Arrow,
	steps []domainStep.Step,
	vars map[string]string,
) error {
	referenced := stepreferences.StepReferences(steps)
	for _, declared := range arrow.Variables {
		if declared.Default != "" {
			continue
		}
		if _, used := referenced[declared.Name]; !used {
			continue
		}
		if value, resolved := vars[declared.Name]; !resolved || value == "" {
			return fmt.Errorf("%w: %q", apperrors.ErrMissingVariable, declared.Name)
		}
	}
	return nil
}

// applyUserVars copies the caller's variables over the resolved ones, skipping
// the built-ins. Requests carrying a built-in are already rejected upstream;
// this keeps the computed value authoritative for every other caller too.
func applyUserVars(
	vars map[string]string,
	userVars map[string]string,
) {
	for name, value := range userVars {
		if domain.IsReservedVariable(name) {
			continue
		}
		vars[name] = value
	}
}

// WorkDirError reports a workdir the vault could not give ns. It is fatal:
// steps would otherwise run in the daemon's own working directory. A workdir
// another identity owns (a case-folded directory from an earlier layout) is a
// conflict the user resolves by removing that identity.
func WorkDirError(
	ns domain.Namespace,
	err error,
) error {
	if errors.Is(err, vault.ErrWorkDirCollision) {
		return fmt.Errorf("workdir %s: another identity's workdir occupies its path, remove that identity first: %w: %w", ns, apperrors.ErrAlreadyExists, err)
	}
	return fmt.Errorf("workdir %s: %w", ns, err)
}
