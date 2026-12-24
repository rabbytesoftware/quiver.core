package listing

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func Listing(
	ctx context.Context,
	db storage.Store,
	userInstalled *bool,
) ([]models.ArrowView, error) {
	vms, err := db.FindAll(ctx)
	if err != nil {
		return nil, err
	}

	kept := filtered(vms, userInstalled)
	views := make([]models.ArrowView, 0, len(kept))
	for _, vm := range kept {
		views = append(views, models.ArrowView{
			Namespace: vm.Namespace,
			Metadata:  vm.Metadata,
			Versions:  versionViews(vm.Versions),
		})
	}
	return views, nil
}

func filtered(
	vms []storage.ViewModel,
	userInstalled *bool,
) []storage.ViewModel {
	if userInstalled == nil {
		return vms
	}
	return slices.DeleteFunc(vms, func(vm storage.ViewModel) bool {
		return hasUserInstalled(vm.Versions) != *userInstalled
	})
}

func hasUserInstalled(
	versions []storage.VersionRef,
) bool {
	return slices.ContainsFunc(versions, func(v storage.VersionRef) bool {
		return v.Metadata.UserInstalled
	})
}

func versionViews(
	versions []storage.VersionRef,
) []models.VersionView {
	views := make([]models.VersionView, 0, len(versions))
	for _, v := range versions {
		views = append(views, models.VersionView{
			Namespace: v.Namespace,
			Metadata:  v.Metadata,
			State:     domain.ArrowStateAbsent,
		})
	}
	return views
}
