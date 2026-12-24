package recording_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestFilename_Name_IsOneSafeComponent(
	t *testing.T,
) {
	testCases := []struct {
		name string
		want string
	}{
		{"github.com/user/repo@stable", "github.com%2Fuser%2Frepo@stable"},
		{"_execute", "_execute"},
		{"Backup", "%42ackup"},
		{"a:b*c", "a%3Ab%2Ac"},
		{"", "%"},
		{".", "%."},
		{"..", "%.."},
		{"é", "%C3%A9"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, recording.Filename(tc.name))
		})
	}
}

func TestFilename_LongNames_StayShortAndApart(
	t *testing.T,
) {
	first := recording.Filename(strings.Repeat("a", 400) + "1")
	second := recording.Filename(strings.Repeat("a", 400) + "2")

	assert.Len(t, first, 128)
	assert.Len(t, second, 128)
	assert.NotEqual(t, first, second)
	assert.Equal(t, first, recording.Filename(strings.Repeat("a", 400)+"1"))
}
