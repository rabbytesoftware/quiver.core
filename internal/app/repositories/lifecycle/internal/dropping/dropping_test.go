package dropping

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	library = domain.Namespace("github.com/acme/library@stable")
	tools   = domain.Namespace("github.com/acme/tools@stable")
	gone    = domain.Namespace("github.com/acme/gone@stable")
)

type shelf struct {
	state    domain.ArrowState
	isWanted bool
	hasNeeds bool
	refused  map[string]error
	calls    []string
	stillYes func(ctx context.Context) (bool, error)
}

func (s *shelf) note(
	call string,
	ns domain.Namespace,
) error {
	s.calls = append(s.calls, call+" "+ns.String())
	return s.refused[call]
}

func (s *shelf) ResolveCatalogued(
	_ context.Context,
	ns domain.Namespace,
) (domain.Namespace, error) {
	if ns == gone {
		return "", apperrors.ErrNotFound
	}
	return ns, s.refused["resolve"]
}

func (s *shelf) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return &domain.Arrow{Namespace: ns}, s.refused["get"]
}

func (s *shelf) MarkDropped(
	_ context.Context,
	ns domain.Namespace,
) error {
	return s.note("dropped", ns)
}

func (s *shelf) MarkNeeded(
	_ context.Context,
	ns domain.Namespace,
) error {
	return s.note("needed", ns)
}

func (s *shelf) GetState(
	context.Context,
	domain.Namespace,
) (domain.ArrowState, error) {
	return s.state, s.refused["state"]
}

func (s *shelf) HasDependents(
	context.Context,
	domain.Namespace,
	domain.Namespace,
) (bool, error) {
	return s.hasNeeds, s.refused["dependents"]
}

func (s *shelf) IsWanted(
	context.Context,
	domain.Arrow,
) (bool, error) {
	return s.isWanted, s.refused["wanted"]
}

func (s *shelf) Retire(
	_ context.Context,
	ns domain.Namespace,
	_ domain.ArrowState,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	s.stillYes = isUnneeded
	return s.note("retire", ns)
}

func (s *shelf) dropping() *Dropping {
	return New(s, s, s, s, s)
}

func answering(
	isNamed bool,
	err error,
) func(
	ctx context.Context,
) (bool, error) {
	return func(
		context.Context,
	) (bool, error) {
		return isNamed, err
	}
}

func TestDrop_AllAreMarkedBeforeOneIsLetGo(
	t *testing.T,
) {
	marked := []string{"dropped " + library.String(), "dropped " + tools.String()}
	testCases := []struct {
		name    string
		refused map[string]error
		want    []string
		err     error
	}{
		{"both go", nil, append(marked, "retire "+library.String(), "retire "+tools.String()), nil},
		{"one can't go yet", map[string]error{"retire": assert.AnError}, append(marked, "retire "+library.String(), "retire "+tools.String()), nil},
		{"a mark can't be written", map[string]error{"dropped": assert.AnError}, marked[:1], assert.AnError},
		{"the library can't be read", map[string]error{"resolve": assert.AnError}, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := &shelf{state: domain.ArrowStateReady, refused: tc.refused}

			err := now.dropping().Drop(t.Context(), []domain.Namespace{gone, library, tools})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, now.calls)
		})
	}
}

func TestLetGo(
	t *testing.T,
) {
	refusing := func(call string) map[string]error { return map[string]error{call: assert.AnError} }
	retired, needed := []string{"retire " + library.String()}, []string{"needed " + library.String()}
	testCases := []struct {
		name    string
		now     shelf
		isNamed func(ctx context.Context) (bool, error)
		want    []string
	}{
		{"nobody needs it", shelf{state: domain.ArrowStateReady}, byNobodyElse, retired},
		{"it isn't installed", shelf{state: domain.ArrowStateAbsent}, byNobodyElse, nil},
		{"it is wanted", shelf{state: domain.ArrowStateReady, isWanted: true}, byNobodyElse, needed},
		{"an arrow needs it", shelf{state: domain.ArrowStateReady, hasNeeds: true}, byNobodyElse, needed},
		{"only a manifest names it", shelf{state: domain.ArrowStateReady}, answering(true, nil), needed},
		{"a manifest can't be read", shelf{state: domain.ArrowStateReady}, answering(false, assert.AnError), nil},
		{"its row can't be read", shelf{state: domain.ArrowStateReady, refused: refusing("get")}, byNobodyElse, nil},
		{"who wants it can't be read", shelf{state: domain.ArrowStateReady, refused: refusing("wanted")}, byNobodyElse, nil},
		{"who needs it can't be read", shelf{state: domain.ArrowStateReady, refused: refusing("dependents")}, byNobodyElse, nil},
		{"its state can't be read", shelf{refused: refusing("state")}, byNobodyElse, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := tc.now

			now.dropping().LetGo(t.Context(), library, tc.isNamed)

			assert.Equal(t, tc.want, now.calls)
		})
	}
}

func TestLetGo_WhoNeedsItIsAskedAgainInItsTurn(
	t *testing.T,
) {
	now := &shelf{state: domain.ArrowStateReady}
	now.dropping().LetGo(t.Context(), library, byNobodyElse)
	now.hasNeeds = true

	stillUnneeded, err := now.stillYes(t.Context())

	require.NoError(t, err)
	assert.False(t, stillUnneeded)
}
