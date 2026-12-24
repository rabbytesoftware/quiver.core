package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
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
		{name: "a method that is listed", rules: map[string]StepRule{RuleInstall: install}, method: RuleInstall, want: install, wantListed: true},
		{name: "a method without texts is listed", rules: map[string]StepRule{RuleStop: {}}, method: RuleStop, wantListed: true},
		{name: "a method that is not listed", rules: map[string]StepRule{RuleInstall: install}, method: RuleExecute},
		{name: "an update follows the install", rules: map[string]StepRule{RuleInstall: install}, method: RuleUpdate, want: install, wantListed: true},
		{name: "an update of its own", rules: map[string]StepRule{RuleInstall: install, RuleUpdate: update}, method: RuleUpdate, want: update, wantListed: true},
		{name: "nothing is listed", method: RuleUpdate},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, listed := ExtensionType{Rules: tc.rules}.RuleFor(tc.method)

			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantListed, listed)
		})
	}
}

func TestExtensionType_Allows(
	t *testing.T,
) {
	portsOnly := ExtensionType{Allow: []allowance.Allowance{allowance.Ports}}

	assert.True(t, portsOnly.Allows(allowance.Ports))
	assert.False(t, portsOnly.Allows(allowance.Dependencies))
	assert.False(t, ExtensionType{}.Allows(allowance.Ports))
}
