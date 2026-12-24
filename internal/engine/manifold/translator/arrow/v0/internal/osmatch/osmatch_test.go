package osmatch_test

import (
	"errors"
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0/internal/osmatch"
)

func TestMatches(
	t *testing.T,
) {
	testCases := []struct {
		name string
		key  string
		want bool
	}{
		{name: "catch all", key: "*", want: true},
		{name: "exact", key: "linux/amd64", want: true},
		{name: "glob on the arch", key: "linux/*", want: true},
		{name: "glob on the os", key: "*/amd64", want: true},
		{name: "another os", key: "darwin/*", want: false},
		{name: "malformed pattern", key: "linux/[", want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := osmatch.Matches(tc.key, domain.OSLinuxAMD64); got != tc.want {
				t.Fatalf("Matches(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

func TestSpecificity_ExactBeatsGlobBeatsCatchAll(
	t *testing.T,
) {
	catchAll := osmatch.Specificity("*")
	glob := osmatch.Specificity("linux/*")
	exact := osmatch.Specificity("linux/amd64")

	if catchAll >= glob || glob >= exact {
		t.Fatalf("ranks = %d, %d, %d, want them rising", catchAll, glob, exact)
	}
}

func TestValue(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		osArch map[string]string
		want   string
	}{
		{name: "no keys falls back to the default", want: "default"},
		{name: "no match falls back to the default", osArch: map[string]string{"darwin/*": "mac"}, want: "default"},
		{name: "glob", osArch: map[string]string{"linux/*": "linux"}, want: "linux"},
		{
			name:   "exact beats every tie below it",
			osArch: map[string]string{"*": "any", "linux/*": "linux", "*/amd64": "amd64", "linux/amd64": "exact"},
			want:   "exact",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := osmatch.Value(step.Overrideable[string]{Default: "default", OSArch: tc.osArch}, domain.OSLinuxAMD64)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("Value = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValue_EqualSpecificity_ReturnsError(
	t *testing.T,
) {
	tied := step.Overrideable[string]{OSArch: map[string]string{"linux/*": "by-os", "*/amd64": "by-arch"}}

	_, err := osmatch.Value(tied, domain.OSLinuxAMD64)

	var ambiguous *models.AmbiguousTargetError
	if !errors.As(err, &ambiguous) {
		t.Fatalf("expected *AmbiguousTargetError, got %v", err)
	}
}
