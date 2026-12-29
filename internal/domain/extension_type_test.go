package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtensionType_RuleFor(
	t *testing.T,
) {
	install := StepRule{Run: []string{"add *"}}
	update := StepRule{Run: []string{"renew *"}}
	testCases := []struct {
		name       string
		rules      map[string]StepRule
		method     string
		want       StepRule
		wantListed bool
	}{
		{name: "listed", rules: map[string]StepRule{"install": install}, method: "install", want: install, wantListed: true},
		{name: "not listed", rules: map[string]StepRule{"install": install}, method: "execute"},
		{name: "update of its own", rules: map[string]StepRule{"install": install, "update": update}, method: "update", want: update, wantListed: true},
		{name: "update follows install", rules: map[string]StepRule{"install": install}, method: "update", want: install, wantListed: true},
		{name: "nothing to follow", method: "update"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rule, listed := ExtensionType{Rules: tc.rules}.RuleFor(tc.method)

			assert.Equal(t, tc.want, rule)
			assert.Equal(t, tc.wantListed, listed)
		})
	}
}
