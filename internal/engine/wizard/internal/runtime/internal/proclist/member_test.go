//go:build darwin || linux

package proclist

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestFamilyOf_OnlyAGroupWithAKnownOneIsTheProgram(
	t *testing.T,
) {
	first := domainRuntime.ProcessID{PID: 10, Birth: "1"}
	child := domainRuntime.ProcessID{PID: 11, Birth: "2"}
	tests := map[string]struct {
		known  []domainRuntime.ProcessID
		want   []domainRuntime.ProcessID
		isOurs bool
	}{
		"the first one has ended":            {[]domainRuntime.ProcessID{first}, []domainRuntime.ProcessID{child}, true},
		"only a child is known":              {[]domainRuntime.ProcessID{child}, []domainRuntime.ProcessID{child}, true},
		"another program has the number now": {[]domainRuntime.ProcessID{{PID: 10, Birth: "0"}}, nil, false},
		"nobody is known":                    {nil, nil, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got, isOurs := familyOf([]member{{ProcessID: first, hasEnded: true}, {ProcessID: child}}, tc.known)

			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.isOurs, isOurs)
		})
	}
}
