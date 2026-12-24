package door_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/door"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const app = domain.Namespace("github.com/user/app@stable")

type guard struct {
	refused string
	calls   []string
}

func (g *guard) asked(
	what string,
) (leave func(), err error) {
	g.calls = append(g.calls, what)
	if what == g.refused {
		return nil, assert.AnError
	}
	return func() { g.calls = append(g.calls, "leave "+what) }, nil
}

func (g *guard) EnterName(
	op string,
	_ domain.Namespace,
) (leave func(), err error) {
	return g.asked(op + " name")
}

func (g *guard) UseName(
	op string,
	_ domain.Namespace,
) (leave func(), err error) {
	return g.asked(op + " use")
}

func (g *guard) EnterNeeds(
	op string,
	_ ...*domain.Arrow,
) (leave func(), err error) {
	return g.asked(op + " needs")
}

func passages() map[string]func(
	d door.Door,
) (func(), error) {
	return map[string]func(
		d door.Door,
	) (func(), error){
		"row":   func(d door.Door) (func(), error) { return d.EnterRow("add", app, &domain.Arrow{}) },
		"use":   func(d door.Door) (func(), error) { return d.UseName("add", app) },
		"needs": func(d door.Door) (func(), error) { return d.EnterNeeds("add", &domain.Arrow{}) },
	}
}

func TestDoor_IsOpenUntilSomebodyGuardsIt(
	t *testing.T,
) {
	for name, pass := range passages() {
		leave, err := pass(door.New())

		require.NoError(t, err, name)
		leave()
	}
}

func TestDoor_AsksItsGuard(
	t *testing.T,
) {
	tests := []struct {
		name    string
		passage string
		refused string
		calls   []string
		want    error
	}{
		{"a row", "row", "", []string{"add name", "add needs"}, nil},
		{"a row whose name is held", "row", "add name", []string{"add name"}, assert.AnError},
		{"a row that needs a name that is held", "row", "add needs", []string{"add name", "add needs", "leave add name"}, assert.AnError},
		{"a use", "use", "", []string{"add use"}, nil},
		{"needs", "needs", "add needs", []string{"add needs"}, assert.AnError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked, entrance := &guard{refused: tt.refused}, door.New()
			entrance.GuardNames(asked)

			leave, err := passages()[tt.passage](entrance)

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, tt.calls, asked.calls)
			assert.Equal(t, tt.want == nil, leave != nil)
		})
	}
}

func TestEnterRow_LeavesBoth(
	t *testing.T,
) {
	asked, entrance := &guard{}, door.New()
	entrance.GuardNames(asked)
	leave, err := entrance.EnterRow("add", app, &domain.Arrow{})
	require.NoError(t, err)

	leave()

	assert.Equal(t, []string{"add name", "add needs", "leave add needs", "leave add name"}, asked.calls)
}
