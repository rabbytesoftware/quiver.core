package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

// release hands the container back the way the daemon does. Closing only the
// handles the test happens to know about leaves the rest open, and an open
// SQLite file is one t.TempDir cannot remove on Windows.
func release(
	t *testing.T,
	c *Container,
) {
	t.Helper()
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
}

func TestNew_Success_PopulatesContainer(t *testing.T) {
	c, err := New(context.Background(), WithHomeDir(t.TempDir()))
	require.NoError(t, err)
	release(t, c)

	assert.NotNil(t, c.Vault)
	assert.NotNil(t, c.Manifold)
	assert.NotNil(t, c.Wizard)
	assert.NotNil(t, c.Netbridge)
	assert.NotNil(t, c.DepTree)
}

func TestNew_ProvidesSurfaceEngine(t *testing.T) {
	home := t.TempDir()
	c, err := New(context.Background(), WithHomeDir(home))
	require.NoError(t, err)
	release(t, c)

	require.NotNil(t, c.Surface)
	assert.Equal(t, metadata.GetRunPathAt(home), filepath.Dir(c.Surface.SocketPath("a/b")))
}

func TestNew_WizardUsesTheContainerHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())

	c, err := New(context.Background(), WithHomeDir(home))
	require.NoError(t, err)
	release(t, c)

	status, err := c.Wizard.PathStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, metadata.GetBinPathAt(home), status.BinDir)
}

func TestNew_WizardResolvesNothingOutsideTheContainerHome(t *testing.T) {
	home := t.TempDir()

	c, err := New(context.Background(), WithHomeDir(home))
	require.NoError(t, err)
	release(t, c)

	status, err := c.Wizard.PathStatus(context.Background())
	require.NoError(t, err)
	for _, dir := range append([]string{status.BinDir}, status.Files...) {
		if !filepath.IsAbs(dir) {
			continue
		}
		rel, err := filepath.Rel(home, dir)
		require.NoError(t, err)
		assert.False(t, strings.HasPrefix(rel, ".."), "%s escapes %s", dir, home)
	}
}

func TestWizardOptions_DefaultHomeHasNoOptions(t *testing.T) {
	assert.Empty(t, wizardOptions(engineOpts{}))
	assert.Len(t, wizardOptions(engineOpts{homeDir: "/h"}), 1)
}

func TestNew_Success_CreatesNetbridgeDBFiles(t *testing.T) {
	home := t.TempDir()

	c, err := New(context.Background(), WithHomeDir(home))
	require.NoError(t, err)
	release(t, c)

	events, err := paths.EventsAt(home)
	require.NoError(t, err)

	assert.FileExists(t, filepath.Join(events, "netbridge.db"))
	assert.FileExists(t, filepath.Join(events, "netbridge_snapshots.db"))
}

func TestNew_NetbridgeEventStoreOpenFails_ReturnsError(t *testing.T) {
	home := t.TempDir()
	events, err := paths.EventsAt(home)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(events, "netbridge.db"), 0o750))

	c, err := New(context.Background(), WithHomeDir(home))
	require.Error(t, err)
	assert.Nil(t, c)
}

func TestNew_NetbridgeSnapshotStoreOpenFails_ReturnsError(t *testing.T) {
	home := t.TempDir()
	events, err := paths.EventsAt(home)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(events, "netbridge_snapshots.db"), 0o750))

	c, err := New(context.Background(), WithHomeDir(home))
	require.Error(t, err)
	assert.Nil(t, c)
}

// The vault is the last fallible step of New for a reason: it opens a database,
// and every failure after it would owe that handle a close. A directory where
// index.db belongs fails the open with netbridge already built, which is the
// path that has to release the two handles taken before it.
func TestNew_VaultIndexUnopenable_ReturnsError(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.MkdirAll(
		filepath.Join(metadata.GetVaultPathAt(home), "index.db"),
		0o750,
	))

	c, err := New(context.Background(), WithHomeDir(home))

	require.Error(t, err)
	assert.Nil(t, c)
}

func TestNew_InvalidHomeDir_ReturnsError(t *testing.T) {
	_, err := New(context.Background(), WithHomeDir(string([]byte{0})))
	assert.Error(t, err)
}

func TestContainer_Start_StartsVaultWithoutBlocking(t *testing.T) {
	c, err := New(context.Background(), WithHomeDir(t.TempDir()))
	require.NoError(t, err)
	release(t, c)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c.Start(ctx)
}

func TestContainer_Shutdown_DrainsNetbridgeThenClosesHandles(t *testing.T) {
	c, err := New(context.Background(), WithHomeDir(t.TempDir()))
	require.NoError(t, err)

	require.NoError(t, c.Shutdown(context.Background()))

	assert.Error(t, c.Shutdown(context.Background()),
		"netbridge must report its aggregate is already drained on a second call")
}

// The vault index is a SQLite file the container opened and nothing else owns.
// POSIX unlinks an open file happily, so a leak here is invisible on macOS and
// Linux and only surfaces on Windows, where the open handle fails the removal.
// Asserting the handle is dead is what makes the ownership testable anywhere.
func TestContainer_Shutdown_ClosesTheVaultIndex(t *testing.T) {
	c, err := New(context.Background(), WithHomeDir(t.TempDir()))
	require.NoError(t, err)

	require.NoError(t, c.Shutdown(context.Background()))

	_, err = c.Vault.SearchArrows(context.Background(), vault.IndexQuery{Text: "chrom"})
	assert.ErrorIs(t, err, vault.ErrClosed,
		"the container owns the vault index and must close it on shutdown")
}

func TestContainer_Shutdown_RunsEveryPhaseDespiteFailure(
	t *testing.T,
) {
	drainErr := errors.New("drain boom")
	eventsErr := errors.New("events boom")
	snapshotsErr := errors.New("snapshots boom")
	vaultErr := errors.New("vault boom")

	v := &mocks.Vault{CloseErr: vaultErr}
	c := &Container{
		Vault:              v,
		Netbridge:          &mocks.Netbridge{ShutdownErr: drainErr},
		Transcript:         &mocks.Transcript{},
		outputTicker:       time.NewTicker(time.Hour),
		netbridgeEvents:    &countingCloser{err: eventsErr},
		netbridgeSnapshots: &countingCloser{err: snapshotsErr},
	}

	err := c.Shutdown(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, drainErr)
	assert.ErrorIs(t, err, eventsErr, "a failed drain must not skip closing the event store")
	assert.ErrorIs(t, err, snapshotsErr, "a failed close must not skip the remaining handles")
	assert.ErrorIs(t, err, vaultErr, "the vault must close even when every phase before it failed")
	assert.Equal(t, 1, v.CloseCalls)
}

func TestContainer_Shutdown_ExhaustedContext_StillReleasesEveryHandle(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	v := &mocks.Vault{}
	events := &countingCloser{}
	snapshots := &countingCloser{}
	c := &Container{
		Vault:              v,
		Netbridge:          &mocks.Netbridge{},
		Transcript:         &mocks.Transcript{},
		outputTicker:       time.NewTicker(time.Hour),
		netbridgeEvents:    events,
		netbridgeSnapshots: snapshots,
	}

	require.NoError(t, c.Shutdown(ctx))

	assert.Equal(t, 1, events.calls)
	assert.Equal(t, 1, snapshots.calls)
	assert.Equal(t, 1, v.CloseCalls, "the vault index must close on a spent budget too")
}

type countingCloser struct {
	err   error
	calls int
}

func (c *countingCloser) Close() error {
	c.calls++
	return c.err
}

// Every platform is a provider, including bitbucket.org, which answers no
// query: dropping it would take its raw-file URLs with it and make its
// manifests unfetchable.
func TestNew_ProvidersCoverEveryPlatform(t *testing.T) {
	c, err := New(context.Background(), WithHomeDir(t.TempDir()))
	require.NoError(t, err)
	release(t, c)

	hosts := make([]string, 0, len(c.Providers))
	searchable := make([]string, 0, len(c.Providers))
	for _, p := range c.Providers {
		hosts = append(hosts, p.Host())
		if p.CanSearch() {
			searchable = append(searchable, p.Host())
		}
	}

	assert.Equal(t, []string{"bitbucket.org", "github.com", "gitlab.com"}, hosts)
	assert.Equal(t, []string{"github.com", "gitlab.com"}, searchable)
}

func TestNewProviders_UnparseableTimeout_FallsBackToTheDefault(t *testing.T) {
	platforms := metadata.Platforms{
		"github.com": {
			Kind:      metadata.KindGitHub,
			SearchURL: "https://api.github.com/search/repositories?q={query}",
		},
	}

	providers, err := newProviders(platforms, config.Search{ProviderTimeout: "not-a-duration"})
	require.NoError(t, err)
	require.Len(t, providers, 1)
	assert.Equal(t, "github.com", providers[0].Host())
}

func TestNewProviders_UnknownKind_ReturnsError(t *testing.T) {
	platforms := metadata.Platforms{
		"example.com": {Kind: "gitea", SearchURL: "https://example.com?q={query}"},
	}

	_, err := newProviders(platforms, config.Search{ProviderTimeout: "10s"})
	require.Error(t, err)
}

// The lookup is where a provider becomes a manifold host: manifold asks by
// namespace, and the host serving that domain answers with its own URL shape.
func TestHostLookup_AnswersForTheHostServingTheNamespace(t *testing.T) {
	providers, err := newProviders(metadata.GetPlatforms(), config.Search{ProviderTimeout: "10s"})
	require.NoError(t, err)

	ns := domain.Namespace("github.com/cli/cli")
	host, ok := hostLookup(providers)(ns)
	require.True(t, ok)

	rawURL, err := host.RawFileURL(ns, "main", "ARROW.md")
	require.NoError(t, err)
	assert.Equal(t, "https://raw.githubusercontent.com/cli/cli/main/ARROW.md", rawURL)
	assert.Equal(t, []string{"main", "master"}, host.DefaultBranches())
}

// A host with no provider is a miss, not a failure: git resolves that namespace
// without any host knowledge at all.
func TestHostLookup_UnknownHostIsAMiss(t *testing.T) {
	providers, err := newProviders(metadata.GetPlatforms(), config.Search{ProviderTimeout: "10s"})
	require.NoError(t, err)

	host, ok := hostLookup(providers)(domain.Namespace("git.example.test/u/r"))
	assert.False(t, ok)
	assert.Nil(t, host)
}

func TestHostLookup_NoProviders_MissesEveryNamespace(t *testing.T) {
	host, ok := hostLookup(nil)(domain.Namespace("github.com/u/r"))
	assert.False(t, ok)
	assert.Nil(t, host)
}

func TestHostLookup_PlatformHosts_AnswerThroughTheHostContract(t *testing.T) {
	providers, err := newProviders(metadata.GetPlatforms(), config.Search{ProviderTimeout: "10s"})
	require.NoError(t, err)

	testCases := []struct {
		name     string
		ns       domain.Namespace
		wantBlob string
		wantPage string
	}{
		{
			name:     "github",
			ns:       "github.com/u/r",
			wantBlob: "https://github.com/u/r/blob/v1/README.md",
			wantPage: "https://github.com/u/r",
		},
		{
			name:     "gitlab",
			ns:       "gitlab.com/u/r",
			wantBlob: "https://gitlab.com/u/r/-/blob/v1/README.md",
			wantPage: "https://gitlab.com/u/r",
		},
		{
			name:     "bitbucket",
			ns:       "bitbucket.org/u/r",
			wantBlob: "https://bitbucket.org/u/r/src/v1/README.md",
			wantPage: "",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			host, ok := hostLookup(providers)(tc.ns)
			require.True(t, ok)

			blob, err := host.BlobFileURL(tc.ns, "v1", "README.md")
			require.NoError(t, err)
			assert.Equal(t, tc.wantBlob, blob)
			assert.Equal(t, tc.wantPage, host.RepoPageURL(tc.ns))
		})
	}
}

func TestAbandonNetbridge_ShutsItDownAndClosesTheStores(
	t *testing.T,
) {
	nb := &mocks.Netbridge{}
	es, ss := &countingCloser{}, &countingCloser{}

	abandonNetbridge(context.Background(), nb, es, ss)

	assert.Equal(t, []string{"shutdown"}, nb.Calls())
	assert.Equal(t, 1, es.calls)
	assert.Equal(t, 1, ss.calls)
}

func TestContainer_Shutdown_EndsWhoFollows(
	t *testing.T,
) {
	c, err := New(t.Context(), WithHomeDir(t.TempDir()))
	require.NoError(t, err)
	key := transcript.Key{Owner: "github.com/user/repo@stable", Method: "_execute", Run: "run-1"}
	sheet, err := c.Transcript.Open(t.Context(), key)
	require.NoError(t, err)
	require.NoError(t, sheet.File.Close())
	feed, err := c.Transcript.Follow(t.Context(), key, 1)
	require.NoError(t, err)

	require.NoError(t, c.Shutdown(t.Context()))

	_, more := <-feed.Parts()
	assert.False(t, more)
	assert.ErrorIs(t, feed.Err(), context.Canceled)
}

func TestNew_RemovesTheClonesAnEarlierCoreLeft(
	t *testing.T,
) {
	home := t.TempDir()
	clones, err := paths.ClonesAt(home)
	require.NoError(t, err)
	left := filepath.Join(clones, "repository-1", "objects")
	require.NoError(t, os.MkdirAll(left, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(left, "pack"), []byte("half"), 0o400))

	c, err := New(context.Background(), WithHomeDir(home))
	require.NoError(t, err)
	release(t, c)

	entries, err := os.ReadDir(clones)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestNew_WhatGoesThroughGitGoesToTheFolderOfCore(
	t *testing.T,
) {
	home := t.TempDir()
	c, err := New(context.Background(), WithHomeDir(home))
	require.NoError(t, err)
	release(t, c)
	clones := metadata.GetClonesPathAt(home)
	require.NoError(t, os.RemoveAll(clones))

	_, _, _, err = c.Manifold.ResolveArrow(context.Background(), "127.0.0.1:1/user/repo")

	assert.ErrorContains(t, err, clones)
}
