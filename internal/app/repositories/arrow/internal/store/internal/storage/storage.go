package storage

import (
	"context"
	"fmt"
	"slices"
	"time"

	gormdb "gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Store interface {
	Listing

	Save(
		ctx context.Context,
		vm ViewModel,
	) error
	SaveVersion(
		ctx context.Context,
		ns domain.Namespace,
		arrow domain.Arrow,
	) error
	ClaimVersionCheck(
		ctx context.Context,
		ns domain.Namespace,
		now time.Time,
		ttl time.Duration,
	) (claimed bool, err error)
	Delete(
		ctx context.Context,
		ns string,
	) error
	FindByKey(
		ctx context.Context,
		ns string,
	) (*ViewModel, error)
	FindAll(
		ctx context.Context,
	) ([]ViewModel, error)
	FindRepository(
		ctx context.Context,
		repository string,
	) ([]domain.Arrow, error)
	Search(
		ctx context.Context,
		q Query,
	) ([]ViewModel, error)
}

type storageService struct {
	db *gormdb.DB
}

func New(
	db *gormdb.DB,
) (Store, error) {
	if err := newSchema(db); err != nil {
		return nil, err
	}
	return &storageService{db: db}, nil
}

func (s *storageService) Save(
	ctx context.Context,
	vm ViewModel,
) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gormdb.DB) error {
		return replaceVersions(tx, vm.Namespace.BareNamespace().String(), vm.Versions)
	})
}

func (s *storageService) SaveVersion(
	ctx context.Context,
	ns domain.Namespace,
	arrow domain.Arrow,
) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gormdb.DB) error {
		return replaceVersion(tx, ns, arrow)
	})
}

func (s *storageService) ClaimVersionCheck(
	ctx context.Context,
	ns domain.Namespace,
	now time.Time,
	ttl time.Duration,
) (bool, error) {
	cutoff := now.Add(-ttl).Unix()
	result := s.db.WithContext(ctx).
		Model(&arrowVersionRow{}).
		Where("namespace = ? AND ref = ? AND last_version_check_at < ?",
			ns.BareNamespace().String(), ns.Ref(), cutoff).
		Update("last_version_check_at", now.Unix())
	if result.Error != nil {
		return false, fmt.Errorf("storage: claim version check: %w", result.Error)
	}
	return result.RowsAffected > 0, nil
}

func (s *storageService) Delete(
	ctx context.Context,
	ns string,
) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gormdb.DB) error {
		return deleteNamespace(tx, ns)
	})
}

func (s *storageService) FindByKey(
	ctx context.Context,
	ns string,
) (*ViewModel, error) {
	var parents []arrowRow
	if err := s.db.WithContext(ctx).
		Where("namespace = ?", ns).
		Find(&parents).Error; err != nil {
		return nil, fmt.Errorf("storage: find: %w", err)
	}
	if len(parents) == 0 {
		return nil, nil
	}

	versions, err := loadVersions(s.db.WithContext(ctx), []string{ns})
	if err != nil {
		return nil, err
	}

	vms := assemble(parents, versions)
	return &vms[0], nil
}

func (s *storageService) FindAll(
	ctx context.Context,
) ([]ViewModel, error) {
	var parents []arrowRow
	if err := s.db.WithContext(ctx).
		Order("namespace").
		Find(&parents).Error; err != nil {
		return nil, fmt.Errorf("storage: find all: %w", err)
	}

	rows, err := loadVersionRows(s.db.WithContext(ctx), nil)
	if err != nil {
		return nil, err
	}
	versions := readableVersions(ctx, rows)
	isUnreadable := func(parent arrowRow) bool { return len(versions[parent.Namespace]) == 0 }
	return assemble(slices.DeleteFunc(parents, isUnreadable), versions), nil
}

func (s *storageService) FindRows(
	ctx context.Context,
) ([]domain.Namespace, error) {
	return loadRowNames(s.db.WithContext(ctx))
}

func (s *storageService) FindVersions(
	ctx context.Context,
	ns domain.Namespace,
) ([]VersionRef, error) {
	bare := ns.BareNamespace().String()
	rows, err := loadVersionRows(s.db.WithContext(ctx), []string{bare})
	if err != nil {
		return nil, err
	}
	return readableVersions(ctx, rows)[bare], nil
}

func (s *storageService) FindRepository(
	ctx context.Context,
	repository string,
) ([]domain.Arrow, error) {
	return loadRepository(s.db.WithContext(ctx), repository)
}

func (s *storageService) Search(
	ctx context.Context,
	q Query,
) ([]ViewModel, error) {
	db := s.db.WithContext(ctx)
	parents, err := searchParents(db, q)
	if err != nil {
		return nil, err
	}
	if len(parents) == 0 {
		return []ViewModel{}, nil
	}

	versions, err := loadVersions(db, namespacesOf(parents))
	if err != nil {
		return nil, err
	}
	return assemble(parents, versions), nil
}
