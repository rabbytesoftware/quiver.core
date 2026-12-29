package methodlist

import (
	"maps"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/consent"
)

type OpensFn func(
	arrow domain.Arrow,
	target domain.Target,
	method string,
) []string

func MethodList(
	arrow domain.Arrow,
	os domain.OS,
	opens OpensFn,
) []domain.MethodEntry {
	target, supported := arrow.Targets[os]
	if !supported {
		return nil
	}
	names := slices.Concat(lifecycleOf(arrow, os), customOf(target))
	entries := make([]domain.MethodEntry, len(names))
	for i, name := range names {
		entries[i] = domain.MethodEntry{
			Name:        name,
			AvailableIn: target.Methods[name].AvailableIn,
			Consent:     consentTo(arrow.Namespace, opens(arrow, target, name)),
		}
	}
	return entries
}

func lifecycleOf(
	arrow domain.Arrow,
	os domain.OS,
) []string {
	names := []string{
		domain.MethodInstall,
		domain.MethodUpdate,
		domain.MethodExecute,
		domain.MethodStop,
		domain.MethodUninstall,
	}
	return slices.DeleteFunc(names, func(
		name string,
	) bool {
		return !can(arrow, os, name)
	})
}

func can(
	arrow domain.Arrow,
	os domain.OS,
	method string,
) bool {
	target := arrow.Targets[os]
	switch method {
	case domain.MethodExecute:
		return len(target.Lifecycle.Execute) > 0
	case domain.MethodStop:
		return len(target.Lifecycle.Execute) > 0 || len(customOf(target)) > 0
	default:
		return true
	}
}

func customOf(
	target domain.Target,
) []string {
	unordered := slices.DeleteFunc(slices.Sorted(maps.Keys(target.Methods)), func(name string) bool {
		return slices.Contains(target.MethodOrder, name)
	})
	return slices.DeleteFunc(slices.Concat(target.MethodOrder, unordered), func(name string) bool {
		return len(target.Methods[name].Steps) == 0
	})
}

func consentTo(
	ns domain.Namespace,
	ports []string,
) consent.Consent {
	if len(ports) == 0 {
		return consent.For(nil)
	}
	return consent.For([]consent.Permission{{
		Type:  consent.PermissionTypeInternet,
		Arrow: ns.String(),
		Ports: ports,
	}})
}
