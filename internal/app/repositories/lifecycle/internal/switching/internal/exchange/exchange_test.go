package exchange_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/switching/internal/exchange"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestAnswers(
	t *testing.T,
) {
	offered := []domain.Variable{{Name: "GREETING", Default: "hello"}}
	required := []domain.Variable{{Name: "GREETING"}}
	testCases := []struct {
		name    string
		old     []domain.Variable
		next    []domain.Variable
		lastRun map[string]string
		asked   map[string]string
		want    map[string]string
	}{
		{name: "nothing ran", old: offered, next: offered, want: map[string]string{}},
		{name: "set", old: offered, next: offered, lastRun: map[string]string{"GREETING": "ahoy"}, want: map[string]string{"GREETING": "ahoy"}},
		{name: "left at the old default", old: offered, next: []domain.Variable{{Name: "GREETING", Default: "hi"}}, lastRun: map[string]string{"GREETING": "hello"}, want: map[string]string{}},
		{name: "asked again", old: offered, next: offered, lastRun: map[string]string{"GREETING": "ahoy"}, asked: map[string]string{"GREETING": "hey"}, want: map[string]string{"GREETING": "hey"}},
		{name: "gone in the new version", old: offered, lastRun: map[string]string{"GREETING": "ahoy"}, want: map[string]string{}},
		{name: "required by the new version", old: offered, next: required, lastRun: map[string]string{"GREETING": "ahoy"}, want: map[string]string{}},
		{name: "required by the old version", old: required, next: offered, lastRun: map[string]string{"GREETING": "ahoy"}, want: map[string]string{}},
		{name: "computed", old: offered, next: offered, lastRun: map[string]string{"REF": "v1", "api": "9310"}, want: map[string]string{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := exchange.Answers(&domain.Arrow{Variables: tc.old}, &domain.Arrow{Variables: tc.next}, tc.lastRun, tc.asked)

			assert.Equal(t, tc.want, got)
		})
	}
}
