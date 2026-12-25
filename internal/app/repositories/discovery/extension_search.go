package discovery

import (
	"context"
	"errors"
	"fmt"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensiontopic"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
)

var errNotWanted = errors.New("not one of the extensions that are looked for")

func (d *discovery) DiscoverExtensions(
	ctx context.Context,
	q ExtensionQuery,
	emit func(Result),
) (Outcome, error) {
	text := strings.TrimSpace(q.Text)
	if text == "" {
		return Outcome{}, fmt.Errorf("discovery: extensions of %s: %w", q.Parent, apperrors.ErrSearchWordsRequired)
	}
	parents, err := d.parents(ctx, q.Parent)
	if err != nil {
		return Outcome{}, fmt.Errorf("discovery: read %s: %w", q.Parent, err)
	}

	candidates, outcomes := d.runSearch(ctx, provider.SearchRequest{
		Text:   text,
		Topics: []string{extensiontopic.ExtensionTopic(q.Parent)},
		Limit:  d.limit,
	}, PassTagged)
	unique := dedupe(candidates)
	counted := d.verifyInto(ctx, unique, newStream(emit, acceptedExtension(q, parents)), noGoal)

	return Outcome{
		Found:     len(unique),
		Verified:  counted.verified,
		Skipped:   counted.skipped,
		Providers: outcomes,
	}, nil
}

func acceptedExtension(
	q ExtensionQuery,
	parents []domain.Arrow,
) func(
	arrow domain.Arrow,
) bool {
	return func(
		arrow domain.Arrow,
	) bool {
		problems := extensionfit.ClosestFit(parents, arrow, domain.CurrentOS())
		return q.asksFor(arrow.Extends) && len(problems) == 0
	}
}
