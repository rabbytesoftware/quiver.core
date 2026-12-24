package v0

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestTextsV0_UnmarshalYAML(
	t *testing.T,
) {
	testCases := []struct {
		name string
		in   string
		want textsV0
	}{
		{name: "one text", in: `"add *"`, want: textsV0{"add *"}},
		{name: "an empty text", in: `""`, want: textsV0{""}},
		{name: "a list", in: `["add *", "put *"]`, want: textsV0{"add *", "put *"}},
		{name: "a text used again", in: `[&add "add *", *add]`, want: textsV0{"add *", "add *"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var got textsV0

			require.NoError(t, yaml.Unmarshal([]byte(tc.in), &got))
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTextsV0_UnmarshalYAML_Mapping(
	t *testing.T,
) {
	var got textsV0

	assert.Error(t, yaml.Unmarshal([]byte("{linux: add}"), &got))
}
