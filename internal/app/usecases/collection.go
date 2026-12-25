package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowrepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	quiverrepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/collection"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type arrowCache interface {
	ResolveManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ResolveFoundManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
}

// CollectionUsecase is the public contract for collection operations.
type CollectionUsecase interface {
	Follow(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Unfollow(
		ctx context.Context,
		ns domain.Namespace,
	) error
	List(
		ctx context.Context,
		followed *bool,
	) ([]models.CollectionListDTO, error)
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*models.CollectionDetailDTO, error)
	Seed(
		ctx context.Context,
		ns domain.Namespace,
		data []byte,
	) error
	GetManifest(
		ctx context.Context,
		ns domain.Namespace,
	) ([]byte, error)
	ValidateManifest(
		ctx context.Context,
		data []byte,
	) (*models.ValidationResult, error)
}

type quiverUsecase struct {
	repo     quiverrepo.Collection
	arrows   arrowCache
	manifold manifold.Manifold
	vault    vault.Vault
}

func NewCollectionUsecase(
	repo quiverrepo.Collection,
	arrows arrowrepo.Arrow,
	m manifold.Manifold,
	v vault.Vault,
) CollectionUsecase {
	return &quiverUsecase{
		repo:     repo,
		arrows:   arrows,
		manifold: m,
		vault:    v,
	}
}

func (u *quiverUsecase) memberManifest(
	ctx context.Context,
	member domain.CollectionArrow,
) (*domain.Arrow, error) {
	if member.IsLocal {
		return u.arrows.ResolveManifest(ctx, member.Namespace)
	}
	return u.arrows.ResolveFoundManifest(ctx, member.Namespace)
}

func (u *quiverUsecase) Follow(
	ctx context.Context,
	ns domain.Namespace,
) error {
	coll, err := u.repo.Get(ctx, ns)
	if err != nil {
		return fmt.Errorf("follow collection: %w", err)
	}
	if coll == nil {
		return apperrors.ErrNotFound
	}

	return u.repo.Follow(ctx, ns, coll, u.warmMembers(ctx, coll.Arrows))
}

func (u *quiverUsecase) warmMembers(
	ctx context.Context,
	members []domain.CollectionArrow,
) []domain.Namespace {
	var failures []domain.Namespace
	for _, member := range members {
		_, err := u.memberManifest(ctx, member)
		if err == nil {
			continue
		}
		slog.WarnContext(ctx, "follow: read a member of the collection", "ns", member.Namespace, "err", err)
		failures = append(failures, member.Namespace)
	}
	return failures
}

func (u *quiverUsecase) Unfollow(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return u.repo.Unfollow(ctx, ns)
}

func (u *quiverUsecase) Get(
	ctx context.Context,
	ns domain.Namespace,
) (*models.CollectionDetailDTO, error) {
	coll, err := u.repo.Get(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("get quiver: %w", err)
	}
	if coll == nil {
		return nil, apperrors.ErrNotFound
	}

	arrows := u.describeMembers(ctx, coll.Arrows)

	followed, _ := u.repo.IsFollowed(ctx, ns)

	return &models.CollectionDetailDTO{
		Namespace:   ns,
		Name:        coll.Meta.Name,
		Description: coll.Meta.Description,
		URL:         coll.Meta.URL,
		Maintainers: coll.Meta.Maintainers,
		Tags:        coll.Meta.Tags,
		Media:       coll.Meta.Media,
		Arrows:      arrows,
		Followed:    followed,
	}, nil
}

const memberResolveConcurrency = 8

func (u *quiverUsecase) describeMembers(
	ctx context.Context,
	members []domain.CollectionArrow,
) []models.CollectionArrowDTO {
	dtos := make([]models.CollectionArrowDTO, len(members))
	next := make(chan int)
	var describing sync.WaitGroup
	describe := func() { u.describeEach(ctx, members, dtos, next) }
	for range min(memberResolveConcurrency, len(members)) {
		describing.Go(describe)
	}
	for i := range members {
		next <- i
	}
	close(next)
	describing.Wait()
	return dtos
}

func (u *quiverUsecase) describeEach(
	ctx context.Context,
	members []domain.CollectionArrow,
	dtos []models.CollectionArrowDTO,
	next <-chan int,
) {
	for i := range next {
		dtos[i] = u.describeMember(ctx, members[i])
	}
}

func (u *quiverUsecase) describeMember(
	ctx context.Context,
	member domain.CollectionArrow,
) models.CollectionArrowDTO {
	unread := models.CollectionArrowDTO{Namespace: member.Namespace}
	if ctx.Err() != nil {
		return unread
	}
	manifest, err := u.memberManifest(ctx, member)
	if err != nil {
		slog.WarnContext(ctx, "collection: read a member", "ns", member.Namespace, "err", err)
	}
	if manifest == nil {
		return unread
	}
	return models.CollectionArrowDTO{
		Namespace:   member.Namespace,
		Resolved:    true,
		Name:        manifest.Name,
		Description: manifest.Description,
		Media:       manifest.Media,
	}
<<<<<<< HEAD
=======
	dto.Resolved = true
	dto.Extension = models.ExtensionOf(*manifest)
	dto.Name = manifest.Name
	dto.Description = manifest.Description
	dto.Media = manifest.Media
>>>>>>> 0bde1c23
}

func (u *quiverUsecase) List(
	ctx context.Context,
	followed *bool,
) ([]models.CollectionListDTO, error) {
	followedQuivers, err := u.repo.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list quivers: %w", err)
	}

	if followed != nil && !*followed {
		return u.listUnfollowed(ctx, followedQuivers)
	}

	result := u.buildFollowedDTOs(followedQuivers)

	if followed == nil {
		unfollowed, unfollowedErr := u.listUnfollowed(ctx, followedQuivers)
		if unfollowedErr == nil {
			result = append(result, unfollowed...)
		}
	}

	return result, nil
}

func (u *quiverUsecase) buildFollowedDTOs(
	quivers []domain.Collection,
) []models.CollectionListDTO {
	result := make([]models.CollectionListDTO, 0, len(quivers))
	for _, q := range quivers {
		result = append(result, models.CollectionListDTO{
			Namespace:   q.Namespace,
			Name:        q.Meta.Name,
			Description: q.Meta.Description,
			Tags:        q.Meta.Tags,
			ArrowCount:  len(q.Arrows),
			Followed:    true,
		})
	}
	return result
}

func (u *quiverUsecase) listUnfollowed(
	ctx context.Context,
	followedQuivers []domain.Collection,
) ([]models.CollectionListDTO, error) {
	cached, err := u.vault.ListCachedCollections(ctx)
	if err != nil {
		return nil, fmt.Errorf("list quivers: %w", err)
	}
	followedSet := make(map[domain.Namespace]struct{}, len(followedQuivers))
	for _, q := range followedQuivers {
		followedSet[q.Namespace] = struct{}{}
	}
	var result []models.CollectionListDTO
	for _, ns := range cached {
		if _, ok := followedSet[ns]; ok {
			continue
		}
		coll, getErr := u.repo.Get(ctx, ns)
		if getErr != nil || coll == nil {
			continue
		}
		result = append(result, models.CollectionListDTO{
			Namespace:   ns,
			Name:        coll.Meta.Name,
			Description: coll.Meta.Description,
			Tags:        coll.Meta.Tags,
			ArrowCount:  len(coll.Arrows),
			Followed:    false,
		})
	}
	return result, nil
}

func (u *quiverUsecase) Seed(
	ctx context.Context,
	ns domain.Namespace,
	data []byte,
) error {
	coll, err := u.manifold.ParseCollection(data, ns)
	if err != nil {
		return fmt.Errorf("seed quiver: %w: %w", apperrors.ErrInvalidManifest, err)
	}
	if _, err := u.vault.PutCollection(ctx, ns, coll); err != nil {
		return fmt.Errorf("seed quiver: %w", err)
	}
	return nil
}

func (u *quiverUsecase) GetManifest(
	ctx context.Context,
	ns domain.Namespace,
) ([]byte, error) {
	coll, err := u.repo.Get(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("get collection manifest: %w", err)
	}
	if coll == nil {
		return nil, apperrors.ErrNotFound
	}
	type arrowView struct {
		Namespace domain.Namespace `json:"namespace"`
	}
	type manifestView struct {
		Namespace domain.Namespace      `json:"namespace"`
		Meta      domain.CollectionMeta `json:"meta"`
		Arrows    []arrowView           `json:"arrows"`
	}
	arrowViews := make([]arrowView, len(coll.Arrows))
	for i, a := range coll.Arrows {
		arrowViews[i].Namespace = a.Namespace
	}
	data, err := json.Marshal(manifestView{
		Namespace: coll.Namespace,
		Meta:      coll.Meta,
		Arrows:    arrowViews,
	})
	if err != nil {
		return nil, fmt.Errorf("get collection manifest: marshal: %w", err)
	}
	return data, nil
}

func (u *quiverUsecase) ValidateManifest(
	_ context.Context,
	data []byte,
) (*models.ValidationResult, error) {
	_, err := u.manifold.ParseCollection(data, "validation.dummy/collection")
	if err == nil {
		return &models.ValidationResult{
			Valid:                true,
			SupportedPlatforms:   []domain.OS{},
			UnsupportedPlatforms: []domain.OS{},
		}, nil
	}
	return invalidQuiverManifestResult(err), nil
}

func invalidQuiverManifestResult(err error) *models.ValidationResult {
	var ruleErrs ruleset.RuleErrors
	if errors.As(err, &ruleErrs) {
		errs := make([]models.ValidationError, len(ruleErrs))
		for i, e := range ruleErrs {
			errs[i] = models.ValidationError{
				Field:   e.Field,
				Rule:    e.Rule,
				Message: e.Message,
			}
		}
		return &models.ValidationResult{
			Valid:                false,
			Errors:               errs,
			SupportedPlatforms:   []domain.OS{},
			UnsupportedPlatforms: []domain.OS{},
		}
	}
	return &models.ValidationResult{
		Valid: false,
		Errors: []models.ValidationError{{
			Rule:    "parse_error",
			Message: err.Error(),
		}},
		SupportedPlatforms:   []domain.OS{},
		UnsupportedPlatforms: []domain.OS{},
	}
}
