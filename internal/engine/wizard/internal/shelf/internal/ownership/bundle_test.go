package ownership

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

func TestBundleTagHolder(t *testing.T) {
	bundle := filepath.Join("Applications", "Tool.app")
	testCases := []struct {
		name string
		tag  string
		want Holder
	}{
		{name: "tag naming this bundle is owned", tag: BundleTag(mocks.BareA, "/wd", bundle), want: Holder{Exists: true, Namespace: mocks.BareA, Target: "/wd"}},
		{name: "tag without a workdir is owned from nowhere", tag: mocks.BareA.String() + "\nTool.app", want: Holder{Exists: true, Namespace: mocks.BareA}},
		{name: "tag copied from another bundle is not owned", tag: BundleTag(mocks.BareA, "/wd", filepath.Join("Applications", "Other.app"))},
		{name: "namespace-only tag is not owned", tag: mocks.BareA.String()},
		{name: "no tag is not owned", tag: ""},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, bundleTagHolder(tc.tag, bundle))
		})
	}
}

func TestBundles_Holder_NonDirectoryIsUnmanaged(t *testing.T) {
	b := NewBundles(&mocks.Tagger{})
	file := filepath.Join(t.TempDir(), "Tool.app")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	got, err := b.Holder(file)

	require.NoError(t, err)
	assert.Equal(t, Holder{Exists: true}, got)
}

func TestBundles_Holder_Absent(t *testing.T) {
	b := NewBundles(&mocks.Tagger{})

	got, err := b.Holder(filepath.Join(t.TempDir(), "missing.app"))

	require.NoError(t, err)
	assert.Equal(t, Holder{}, got)
}

func TestBundles_Holder_InspectError(t *testing.T) {
	mocks.RequireUnixHost(t)
	b := NewBundles(&mocks.Tagger{})
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	_, err := b.Holder(filepath.Join(file, "Tool.app"))

	require.Error(t, err)
}

func TestBundles_Holder_TaggedBundleIsOwned(t *testing.T) {
	tagger := &mocks.Tagger{}
	b := NewBundles(tagger)
	bundle := filepath.Join(t.TempDir(), "Tool.app")
	mocks.WriteBundle(t, bundle, "x")
	require.NoError(t, b.Tag(bundle, mocks.BareA, "/wd", bundle))

	got, err := b.Holder(bundle)

	require.NoError(t, err)
	assert.Equal(t, Holder{Exists: true, Namespace: mocks.BareA, Target: "/wd"}, got)
}

func TestBundles_Owner_ReadErrorIsUnowned(t *testing.T) {
	tagger := &mocks.Tagger{ReadErr: errors.New("boom")}

	assert.Equal(t, Holder{}, NewBundles(tagger).Owner(t.TempDir()))
}

func TestBundles_Tag_WriteError(t *testing.T) {
	tagger := &mocks.Tagger{WriteErr: errors.New("boom")}

	require.ErrorIs(t, NewBundles(tagger).Tag(t.TempDir(), mocks.BareA, "/wd", "Tool.app"), tagger.WriteErr)
}

func TestBundles_Enclosing(t *testing.T) {
	tagger := &mocks.Tagger{}
	b := NewBundles(tagger)
	apps := t.TempDir()
	tagged := filepath.Join(apps, "Tool.app")
	mocks.WriteBundle(t, tagged, "x")
	require.NoError(t, tagger.Write(tagged, BundleTag(mocks.BareA, "/wd", tagged)))
	untagged := filepath.Join(apps, "Other"+models.BundleExt)
	mocks.WriteBundle(t, untagged, "x")

	assert.Equal(t, Holder{Exists: true, Namespace: mocks.BareA, Target: "/wd"}, b.Enclosing(filepath.Join(tagged, "Contents", "MacOS", "tool")))
	assert.Equal(t, Holder{}, b.Enclosing(filepath.Join(untagged, "Contents", "tool")))

	tagger.ReadErr = errors.New("boom")
	assert.Equal(t, Holder{}, b.Enclosing(filepath.Join(tagged, "Contents", "tool")))
}

func TestPlacedAs_IsWhereTheBundleStoodBeforeItWasSetAside(
	t *testing.T,
) {
	folder := filepath.Join("Applications", "Old.app.quiver-old")
	tests := map[string]struct {
		bundle string
		want   string
		aside  bool
	}{
		"in its place":      {bundle: filepath.Join(folder, "Tool.app"), want: filepath.Join(folder, "Tool.app")},
		"set aside":         {bundle: filepath.Join(folder, "Tool.app.quiver-old"), want: filepath.Join(folder, "Tool.app"), aside: true},
		"the second one":    {bundle: filepath.Join(folder, "Tool.app.quiver-old2"), want: filepath.Join(folder, "Tool.app"), aside: true},
		"about to come":     {bundle: filepath.Join(folder, "Tool.app.quiver-new"), want: filepath.Join(folder, "Tool.app.quiver-new")},
		"a file, no bundle": {bundle: filepath.Join(folder, "tool.quiver-old"), want: filepath.Join(folder, "tool.quiver-old")},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, PlacedAs(tc.bundle))
			assert.Equal(t, tc.aside, IsBundleAside(filepath.Base(tc.bundle)))
		})
	}
}

func TestBundles_Owner_OfOneSetAside_IsWhoPlacedIt(
	t *testing.T,
) {
	b := NewBundles(&mocks.Tagger{})
	aside := filepath.Join(t.TempDir(), "Tool.app.quiver-old")
	mocks.WriteBundle(t, aside, "v1")
	require.NoError(t, b.Tag(aside, mocks.BareA, "/wd", "Tool.app"))

	assert.Equal(t, Holder{Exists: true, Namespace: mocks.BareA, Target: "/wd"}, b.Owner(aside))
}
