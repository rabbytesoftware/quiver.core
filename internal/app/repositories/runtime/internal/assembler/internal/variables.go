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

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/domain/stepreferences"
	"github.com/rabbytesoftware/quiver.core/internal/engine/surface"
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
	DependencyFolders(
		ctx context.Context,
		target domain.Target,
	) map[string]domain.Namespace
}

type variables struct {
	getDepArrow GetArrowFn
	axRuntime   asynx.Asynx[domainRuntime.ArrowRuntime]
	vault       vault.Vault
	nb          Ports
	surfaces    SocketProvider
	os          domain.OS
}

func NewVariables(
	getDepArrow GetArrowFn,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	v vault.Vault,
	nb Ports,
	surfaces SocketProvider,
	os domain.OS,
) Variables {
	return &variables{
		getDepArrow: getDepArrow,
		axRuntime:   axRuntime,
		vault:       v,
		nb:          nb,
		surfaces:    surfaces,
		os:          os,
	}
}

func (v *variables) Resolve(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
	method string,
	steps []domainStep.Step,
	userVars map[string]string,
) (map[string]string, error) {
	builtIn, err := v.builtIns(ctx, ns, arrow)
	if err != nil {
		return nil, err
	}
	socket, err := v.interfaceSocket(ns, steps)
	if err != nil {
		return nil, err
	}
	runtime, err := v.runtimeOf(ctx, ns)
	if err != nil {
		return nil, err
	}
	stored := carriedForward(arrow, runtime)
	chosen := withoutReserved(userVars)
	ports, err := v.reservePorts(ctx, ns, arrow, method, runtime, stored, chosen)
	if err != nil {
		return nil, err
	}
	vars := merged(
		builtIn,
		socket,
		v.ofDependencies(ctx, arrow.Targets[v.os]),
		defaults(arrow),
		withoutPorts(arrow, stored),
		withoutPorts(arrow, chosen),
		ports,
	)
	err = requireReferenced(arrow.Variables, steps, vars)
	if err != nil {
		return nil, err
	}
	return vars, nil
}

func merged(
	layers ...map[string]string,
) map[string]string {
	all := make(map[string]string)
	for _, layer := range layers {
		maps.Copy(all, layer)
	}
	return all
}

func (v *variables) builtIns(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) (map[string]string, error) {
	vars := map[string]string{
		domain.VarArrowNamespace: ns.String(),
		domain.VarPlatform:       v.os.String(),
		domain.VarRef:            arrow.Resolved.RefOr(ns.Ref()),
	}
	if v.vault == nil {
		return vars, nil
	}
	workdir, err := v.vault.WorkDir(ctx, ns)
	if err != nil {
		return nil, WorkDirError(ns, err)
	}
	vars[domain.VarInstallPath] = workdir
	vars[domain.VarWorkdir] = workdir
	return vars, nil
}

func (v *variables) interfaceSocket(
	ns domain.Namespace,
	steps []domainStep.Step,
) (map[string]string, error) {
	if v.surfaces == nil || !slices.ContainsFunc(steps, listensForUI) {
		return nil, nil
	}
	socket, err := v.surfaces.Prepare(ns)
	if errors.Is(err, surface.ErrPathTooLong) {
		return nil, fmt.Errorf("%w: provision interface socket: %w", apperrors.ErrInvalidConfig, err)
	}
	if err != nil {
		return nil, fmt.Errorf("provision interface socket: %w", err)
	}
	return map[string]string{domain.VarArrowUIListen: socket}, nil
}

func listensForUI(
	s domainStep.Step,
) bool {
	run, ok := s.(domainStep.RunStep)
	return ok && run.UI != nil && run.UI.Listens()
}

func (v *variables) ofDependencies(
	ctx context.Context,
	target domain.Target,
) map[string]string {
	vars := make(map[string]string)
	for _, edge := range slices.Concat(target.Tools, target.Services) {
		maps.Copy(vars, v.ofDependency(ctx, edge.Namespace))
	}
	return vars
}

func (v *variables) ofDependency(
	ctx context.Context,
	ns domain.Namespace,
) map[string]string {
	name := ns.BareNamespace().String()
	dependency, err := v.getDepArrow(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	if err != nil {
		slog.WarnContext(ctx, "resolve variables: dependency not read", "dep", name, "err", err)
		return nil
	}
	target, supported := dependency.Targets[v.os]
	if !supported {
		return nil
	}
	vars := v.dependencyFolder(ctx, name, dependency.Namespace)
	for export, value := range target.Exports {
		vars[name+"."+export] = anchored(value, vars[name+".INSTALL_PATH"])
	}
	return vars
}

func (v *variables) dependencyFolder(
	ctx context.Context,
	name string,
	ns domain.Namespace,
) map[string]string {
	vars := make(map[string]string)
	if v.vault == nil {
		return vars
	}
	workdir, err := v.vault.WorkDir(ctx, ns)
	if err == nil {
		vars[name+".INSTALL_PATH"] = workdir
	}
	return vars
}

func anchored(
	value string,
	installPath string,
) string {
	if installPath == "" || !strings.HasPrefix(value, "./") {
		return value
	}
	return filepath.Join(installPath, value)
}

func defaults(
	arrow *domain.Arrow,
) map[string]string {
	vars := make(map[string]string, len(arrow.Variables))
	for _, declared := range arrow.Variables {
		vars[declared.Name] = declared.Default
	}
	maps.DeleteFunc(vars, func(_, value string) bool { return value == "" })
	return vars
}

func (v *variables) runtimeOf(
	ctx context.Context,
	ns domain.Namespace,
) (domainRuntime.ArrowRuntime, error) {
	runtime, err := v.axRuntime.Get(ctx, ns.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return domainRuntime.ArrowRuntime{}, nil
	}
	if err != nil {
		return domainRuntime.ArrowRuntime{}, fmt.Errorf("resolve variables: read the arrow's runs: %w", err)
	}
	return runtime, nil
}

func carriedForward(
	arrow *domain.Arrow,
	runtime domainRuntime.ArrowRuntime,
) map[string]string {
	if runtime.LastReturn == nil {
		return nil
	}
	carried := maps.Clone(runtime.LastReturn.Variables)
	maps.DeleteFunc(carried, func(name, _ string) bool {
		return isComputed(name) || isDeclaredWithoutDefault(arrow, name)
	})
	return carried
}

func isComputed(
	name string,
) bool {
	return domain.IsReservedVariable(name) || strings.Contains(name, "/")
}

func isDeclaredWithoutDefault(
	arrow *domain.Arrow,
	name string,
) bool {
	return slices.ContainsFunc(arrow.Variables, func(declared domain.Variable) bool {
		return declared.Name == name && declared.Default == ""
	})
}

func withoutReserved(
	userVars map[string]string,
) map[string]string {
	chosen := maps.Clone(userVars)
	maps.DeleteFunc(chosen, func(name, _ string) bool { return domain.IsReservedVariable(name) })
	return chosen
}

func requireReferenced(
	declared []domain.Variable,
	steps []domainStep.Step,
	vars map[string]string,
) error {
	referenced := stepreferences.StepReferences(steps)
	missing := slices.IndexFunc(declared, func(variable domain.Variable) bool {
		_, used := referenced[variable.Name]
		return used && variable.Default == "" && vars[variable.Name] == ""
	})
	if missing < 0 {
		return nil
	}
	return fmt.Errorf("%w: %q", apperrors.ErrMissingVariable, declared[missing].Name)
}

func WorkDirError(
	ns domain.Namespace,
	err error,
) error {
	if errors.Is(err, vault.ErrWorkDirCollision) {
		return fmt.Errorf("workdir %s: another identity's workdir occupies its path, remove that identity first: %w: %w", ns, apperrors.ErrAlreadyExists, err)
	}
	return fmt.Errorf("workdir %s: %w", ns, err)
}
