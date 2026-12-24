package pathsafe

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestEscapedRef(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ref  string
		want string
	}{
		{name: "tag unchanged", ref: "v1.2.0", want: "v1.2.0"},
		{name: "rolling tag unchanged", ref: "nightly", want: "nightly"},
		{name: "channel unchanged", ref: "stable", want: "stable"},
		{name: "dash underscore dot unchanged", ref: "release-1_2.x", want: "release-1_2.x"},
		{name: "branch with slash keeps its nesting", ref: "feat/x", want: "feat/x"},
		{name: "device-like first component unchanged", ref: "aux", want: "aux"},
		{name: "wildcard selector", ref: "v1.*", want: "v1.%2A"},
		{name: "colon", ref: "a:b", want: "a%3Ab"},
		{name: "every windows reserved character", ref: `<>:"|?*\`, want: "%3C%3E%3A%22%7C%3F%2A%5C"},
		{name: "percent is escaped so decoding is unambiguous", ref: "50%", want: "50%25"},
		{name: "control character", ref: "a\tb", want: "a%09b"},
		{name: "dot dot component cannot climb", ref: "..", want: ".%2E"},
		{name: "dot component", ref: ".", want: "%2E"},
		{name: "dot dot inside a path", ref: "x/../y", want: "x/.%2E/y"},
		{name: "trailing dot", ref: "v1.", want: "v1%2E"},
		{name: "trailing space", ref: "v1 ", want: "v1%20"},
		{name: "device name after a slash", ref: "feat/con", want: "feat/%63on"},
		{name: "device name with extension after a slash", ref: "feat/LPT1.txt", want: "feat/%4CPT1.txt"},
		{name: "near device name unchanged", ref: "feat/console", want: "feat/console"},
		{name: "empty ref", ref: "", want: ""},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := escapedRef(tc.ref)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.ref, NamespaceOf("h/u/r@"+got).Ref())
		})
	}
}

func TestCacheName(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ns   domain.Namespace
	}{
		{name: "tag", ns: "github.com/u/r@v1.2.0"},
		{name: "channel", ns: "github.com/u/r@stable"},
		{name: "branch with slash", ns: "github.com/u/r@feat/x"},
		{name: "bare", ns: "github.com/u/r"},
		{name: "empty ref", ns: "github.com/u/r@"},
		{name: "wildcard selector", ns: "github.com/u/r@v1.*"},
		{name: "colon", ns: "github.com/u/r@a:b"},
		{name: "dot dot", ns: "github.com/u/r@.."},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := CacheName(tc.ns)
			assert.False(t, strings.ContainsAny(got, `<>:"|?*\/`), "reserved character in %q", got)
			assert.False(t, strings.HasSuffix(got, "."), "trailing dot in %q", got)
			decoded, err := url.PathUnescape(got)
			require.NoError(t, err)
			assert.Equal(t, string(tc.ns), decoded)
		})
	}
}

func TestNamespaceOf_MalformedEscapeKeptVerbatim(
	t *testing.T,
) {
	assert.Equal(t, domain.Namespace("h/u/r@50%zz"), NamespaceOf("h/u/r@50%zz"))
	assert.Equal(t, domain.Namespace("h/u/r"), NamespaceOf("h/u/r"))
}

func TestCacheName_PlainRefLayoutUnchanged(
	t *testing.T,
) {
	for _, ns := range []domain.Namespace{"github.com/u/r@v1.2.0", "github.com/u/r@stable", "github.com/u/r@nightly-latest", "github.com/u/r"} {
		assert.Equal(t, url.PathEscape(string(ns)), CacheName(ns), "a plain lower-case ref keeps its cache name: %s", ns)
		assert.Equal(t, EarlierCacheName(ns), CacheName(ns))
	}
}

func TestSegment(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ref  string
		want string
	}{
		{name: "tag unchanged", ref: "v1.2.0", want: "v1.2.0"},
		{name: "slash is one segment", ref: "release/1.0", want: "release%2F1.0"},
		{name: "upper case is escaped", ref: "Nightly", want: "%4Eightly"},
		{name: "non-ascii is escaped", ref: "caf\xc3\xa9", want: "caf%C3%A9"},
		{name: "tilde is escaped", ref: "a~b", want: "a%7Eb"},
		{name: "percent is escaped", ref: "50%", want: "50%25"},
		{name: "trailing dot", ref: "v1.", want: "v1%2E"},
		{name: "dot dot", ref: "..", want: ".%2E"},
		{name: "wildcard", ref: "v1.*", want: "v1.%2A"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := segment(tc.ref)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.ref, NamespaceOf("h/u/r@"+got).Ref())
		})
	}
}

func TestCacheName_CutsLongNames(
	t *testing.T,
) {
	long := domain.Namespace("github.com/u/r@release-" + strings.Repeat("x", 240))
	other := domain.Namespace("github.com/u/r@release-" + strings.Repeat("x", 239) + "y")
	escaped := domain.Namespace("github.com/u/r@" + strings.Repeat("X", 120))

	testCases := []struct {
		name string
		ns   domain.Namespace
	}{
		{name: "long plain selector", ns: long},
		{name: "long selector differing only at the end", ns: other},
		{name: "long escaped selector never splits an escape", ns: escaped},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := CacheName(tc.ns)
			assert.LessOrEqual(t, len(got), longestWritten)
			assert.True(t, IsCut(got))
			prefix, _, _ := strings.Cut(got, CutMark)
			_, err := url.PathUnescape(prefix)
			assert.NoError(t, err, "the cut keeps every escape whole: %q", prefix)
		})
	}
	assert.NotEqual(t, CacheName(long), CacheName(other))
	assert.False(t, IsCut(CacheName("github.com/u/r@v1.2.0")))
}

func TestFolders(
	t *testing.T,
) {
	tests := []struct {
		name string
		ns   domain.Namespace
		want []string
	}{
		{name: "one name", ns: "h/u/r@stable", want: []string{"h/u/r@stable"}},
		{name: "no version", ns: "h/u/r", want: []string{"h/u/r"}},
		{name: "a branch", ns: "h/u/r@feat/x", want: []string{"h/u/r@feat%2Fx", "h/u/r@feat/x"}},
		{name: "upper case", ns: "h/u/r@V1", want: []string{"h/u/r@%561", "h/u/r@V1"}},
		{name: "both earlier names", ns: "h/u/r@v1.*", want: []string{"h/u/r@v1.%2A", "h/u/r@v1.*"}},
		{name: "a name that climbs is none", ns: "h/u/r@x/../y", want: []string{"h/u/r@x%2F..%2Fy", "h/u/r@x/.%2E/y"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Folders(tt.ns))
			assert.Equal(t, tt.want[0], Folder(tt.ns))
			assert.Equal(t, tt.want[1:], EarlierFolders(tt.ns))
		})
	}
}
