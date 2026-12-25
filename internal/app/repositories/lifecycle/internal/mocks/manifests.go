package mocks

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const InstalledFilename = "installed"

const NeededByInstalled = domain.Namespace("lib")

type Manifests struct {
	KeepInstalledFn func(
		ns domain.Namespace,
		installed manifest.Fetched,
	) error
	ForgetInstalledFn func(
		ns domain.Namespace,
	) error
	KeepTargetFn func(
		ns domain.Namespace,
		target manifest.Fetched,
	) error
	TargetFn func(
		ns domain.Namespace,
		release domain.Available,
	) *manifest.Fetched
}

func (m *Manifests) KeepInstalled(
	ns domain.Namespace,
	installed manifest.Fetched,
) error {
	if m.KeepInstalledFn != nil {
		return m.KeepInstalledFn(ns, installed)
	}
	return nil
}

func (m *Manifests) Installed(
	ns domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	if release.Commit == "" {
		return nil
	}
	return &manifest.Fetched{Arrow: &domain.Arrow{Namespace: ns}, Filename: InstalledFilename, Release: release, Needs: []domain.Namespace{NeededByInstalled}}
}

func (m *Manifests) ForgetInstalled(
	ns domain.Namespace,
) error {
	if m.ForgetInstalledFn != nil {
		return m.ForgetInstalledFn(ns)
	}
	return nil
}

func (m *Manifests) KeepTarget(
	ns domain.Namespace,
	target manifest.Fetched,
) error {
	if m.KeepTargetFn != nil {
		return m.KeepTargetFn(ns, target)
	}
	return nil
}

func (m *Manifests) Target(
	ns domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	if m.TargetFn != nil {
		return m.TargetFn(ns, release)
	}
	return nil
}

func (m *Manifests) Unrestored() []domain.Namespace {
	return nil
}
