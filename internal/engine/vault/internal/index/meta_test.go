package index

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMetaOf(
	t *testing.T,
) {
	meta := domain.ArrowMeta{Name: "Jira", Tags: []string{"quiver-ext-crowbar"}}
	targets := map[domain.OS]domain.Target{domain.OSWindowsAMD64: {}, domain.OSLinuxAMD64: {}}
	platforms := []domain.OS{domain.OSLinuxAMD64, domain.OSWindowsAMD64}
	types := []domain.ExtensionType{{Key: "theme"}}
	testCases := []struct {
		name string
		in   domain.Arrow
		want Meta
	}{
		{name: "a whole arrow", in: domain.Arrow{ArrowMeta: meta, Targets: targets}, want: Meta{Arrow: meta, OS: platforms}},
		{
			name: "an extension",
			in: domain.Arrow{
				ArrowMeta: meta, Targets: targets, Extensions: types,
				Extends: &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"},
			},
			want: Meta{Arrow: meta, OS: platforms, Extends: "github.com/char2cs/crowbar", ExtensionType: "theme"},
		},
		{
			name: "a parent",
			in:   domain.Arrow{ArrowMeta: meta, Targets: targets, Extensions: types},
			want: Meta{Arrow: meta, OS: platforms, Accepts: types},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, MetaOf(tc.in))
		})
	}
}
