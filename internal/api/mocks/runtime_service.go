package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RuntimeService struct {
	ReadOutputFn    func(ctx context.Context, ns domain.Namespace, method string, since int64, wait bool) (domainRuntime.Output, error)
	DownloadChanges []domainRuntime.DownloadChange
	DownloadErr     error

	InstallStarted      bool
	InstallErr          error
	UninstallErr        error
	ExecuteErr          error
	UpdateStarted       bool
	UpdateErr           error
	StopErr             error
	ResetErr            error
	RuntimeExistsResult bool
	RuntimeExistsErr    error
	GetRuntimeResult    *domainRuntime.ArrowRuntime
	GetRuntimeErr       error
	ListRuntimesResult  []domainRuntime.ArrowRuntime
	ListRuntimesErr     error
	SettlingNamespaces  map[domain.Namespace]bool
	DrainErr            error
}

func (m *RuntimeService) GetRuntime(
	_ context.Context,
	_ domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return m.GetRuntimeResult, m.GetRuntimeErr
}

func (m *RuntimeService) ListRuntimes(
	_ context.Context,
) ([]domainRuntime.ArrowRuntime, error) {
	return m.ListRuntimesResult, m.ListRuntimesErr
}

func (m *RuntimeService) Install(
	_ context.Context,
	_ domain.Namespace,
	_ map[string]string,
) (bool, error) {
	return m.InstallStarted, m.InstallErr
}

func (m *RuntimeService) Uninstall(
	_ context.Context,
	_ domain.Namespace,
	_ map[string]string,
) error {
	return m.UninstallErr
}

func (m *RuntimeService) Execute(
	_ context.Context,
	_ domain.Namespace,
	_ string,
	_ map[string]string,
) error {
	return m.ExecuteErr
}

func (m *RuntimeService) Update(
	_ context.Context,
	_ domain.Namespace,
	_ map[string]string,
) (bool, error) {
	return m.UpdateStarted, m.UpdateErr
}

func (m *RuntimeService) Stop(
	_ context.Context,
	_ domain.Namespace,
) error {
	return m.StopErr
}

func (m *RuntimeService) ChangeDownload(
	_ context.Context,
	_ domain.Namespace,
	change domainRuntime.DownloadChange,
) error {
	m.DownloadChanges = append(m.DownloadChanges, change)
	return m.DownloadErr
}

func (m *RuntimeService) CancelDownload(
	_ context.Context,
	_ domain.Namespace,
) error {
	return m.DownloadErr
}

func (m *RuntimeService) Reset(
	_ context.Context,
	_ domain.Namespace,
) error {
	return m.ResetErr
}

func (m *RuntimeService) RuntimeExists(
	_ context.Context,
	_ domain.Namespace,
) (bool, error) {
	return m.RuntimeExistsResult, m.RuntimeExistsErr
}

func (m *RuntimeService) Start(_ context.Context) {}

func (m *RuntimeService) Settling(ns domain.Namespace) bool {
	return m.SettlingNamespaces[ns]
}

func (m *RuntimeService) Drain(_ context.Context) error {
	return m.DrainErr
}

func (m *RuntimeService) ReadOutput(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	since int64,
	wait bool,
) (domainRuntime.Output, error) {
	if m.ReadOutputFn != nil {
		return m.ReadOutputFn(ctx, ns, method, since, wait)
	}
	return domainRuntime.Output{}, nil
}
