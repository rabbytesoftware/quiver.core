package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtends_NamesOneArrow(
	t *testing.T,
) {
	testCases := []struct {
		name string
		in   Namespace
		want bool
	}{
		{name: "a repository", in: "github.com/char2cs/crowbar", want: true},
		{name: "an arrow of a collection", in: "github.com/char2cs/tools/crowbar", want: true},
		{name: "nothing", in: ""},
		{name: "a name alone", in: "crowbar"},
		{name: "a version", in: "github.com/char2cs/crowbar@stable"},
		{name: "an empty version", in: "github.com/char2cs/crowbar@"},
		{name: "any arrow of an owner", in: "github.com/char2cs/*"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Extends{Arrow: tc.in, Type: "theme"}.NamesOneArrow())
		})
	}
}
