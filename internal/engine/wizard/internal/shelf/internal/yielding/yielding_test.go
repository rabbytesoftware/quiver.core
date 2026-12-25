package yielding

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

type names struct {
	place      string
	claimed    map[models.Claim][]string
	folders    []string
	putBack    []string
	unread     error
	noFolders  error
	notPutBack error
}

func (n *names) Places(
	models.Layout,
) []string {
	return []string{"/elsewhere", n.place}
}

func (n *names) Claimed(
	_ models.Layout,
	claim models.Claim,
) ([]string, error) {
	return n.claimed[claim], n.unread
}

func (n *names) ClaimedFolders(
	models.Layout,
	models.Claim,
) ([]string, error) {
	return n.folders, n.noFolders
}

func (n *names) PutBack(
	_ context.Context,
	folder string,
) error {
	n.putBack = append(n.putBack, folder)
	return n.notPutBack
}

func (n *names) yielding(
	rename func(
		from string,
		to string,
	) error,
) *Yielding {
	return New([]models.Claimant{n}, n, rename)
}

func refuse(
	string,
	string,
) error {
	return assert.AnError
}

type desk struct {
	owner models.Claim
	taker models.Claim
	name  string
	names *names
}

func newDesk(
	t *testing.T,
) desk {
	t.Helper()
	owner, place := models.WorkdirClaim("a", t.TempDir()), t.TempDir()
	d := desk{
		owner: owner, taker: models.WorkdirClaim("b", t.TempDir()), name: filepath.Join(place, "tool"),
		names: &names{place: place, folders: []string{filepath.Join(owner.Workdir, "bin")}},
	}
	d.names.claimed = map[models.Claim][]string{owner: {d.name}}
	d.write(t, "owner")
	return d
}

func (d desk) write(
	t *testing.T,
	content string,
) {
	t.Helper()
	require.NoError(t, os.WriteFile(d.name, []byte(content), 0o600))
}

func (d desk) content(
	t *testing.T,
) string {
	t.Helper()
	content, err := os.ReadFile(d.name)
	require.NoError(t, err)
	return string(content)
}

func (d desk) giveBack(
	t *testing.T,
	rename func(
		from string,
		to string,
	) error,
	from ...models.Claim,
) error {
	t.Helper()
	return d.names.yielding(rename).GiveBack(t.Context(), models.Layout{}, d.owner.Workdir, from)
}

func TestSetAside_WhatFails(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		change func(d *desk)
		rename func(string, string) error
		fails  bool
	}{
		{"nothing is claimed", func(d *desk) { d.names.claimed, d.names.folders = nil, nil }, refuse, false},
		{"the names can't be read", func(d *desk) { d.names.unread = assert.AnError }, os.Rename, true},
		{"the folders can't be read", func(d *desk) { d.names.noFolders = assert.AnError }, os.Rename, true},
		{"a folder can't be noted", func(d *desk) { d.names.folders = []string{"nowhere"} }, os.Rename, true},
		{"a name can't be moved", func(*desk) {}, refuse, true},
		{"no folder can be made", func(d *desk) { d.owner.Workdir = filepath.Join(d.name, "in a file") }, os.Rename, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := newDesk(t)
			claimed := d.names.claimed[d.owner]
			tc.change(&d)
			if d.names.claimed != nil {
				d.names.claimed[d.owner] = claimed
			}

			err := d.names.yielding(tc.rename).SetAside(models.Layout{}, d.owner)

			assert.Equal(t, tc.fails, err != nil)
			assert.Equal(t, "owner", d.content(t))
		})
	}
}

func TestGiveBack(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		change  func(t *testing.T, d desk)
		content string
		fails   bool
	}{
		{"the name is free", func(*testing.T, desk) {}, "owner", false},
		{"one it may be taken from holds it", func(t *testing.T, d desk) {
			d.names.claimed[d.taker] = []string{d.name}
			d.write(t, "taker")
		}, "owner", false},
		{"the one that holds it has no folder to keep it in", func(t *testing.T, d desk) {
			d.names.claimed[d.taker] = []string{d.name}
			d.write(t, "taker")
			require.NoError(t, os.WriteFile(filepath.Join(d.taker.Workdir, aside), nil, 0o600))
		}, "taker", true},
		{"somebody else holds it", func(t *testing.T, d desk) { d.write(t, "stranger") }, "stranger", false},
		{"who holds it can't be read", func(t *testing.T, d desk) {
			d.names.unread = assert.AnError
			d.write(t, "stranger")
		}, "stranger", true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := newDesk(t)
			require.NoError(t, d.names.yielding(os.Rename).SetAside(models.Layout{}, d.owner))
			require.NoFileExists(t, d.name)
			tc.change(t, d)

			err := d.giveBack(t, os.Rename, d.taker)

			assert.Equal(t, tc.fails, err != nil)
			assert.Equal(t, tc.content, d.content(t))
		})
	}
}

func TestGiveBack_WhoHadToGiveItUpGetsItBackLater(
	t *testing.T,
) {
	d := newDesk(t)
	yielding := d.names.yielding(os.Rename)
	require.NoError(t, yielding.SetAside(models.Layout{}, d.owner))
	d.names.claimed[d.taker] = []string{d.name}
	d.write(t, "taker")
	require.NoError(t, d.giveBack(t, os.Rename, d.taker))

	require.NoError(t, yielding.SetAside(models.Layout{}, d.owner))
	require.NoError(t, yielding.GiveBack(t.Context(), models.Layout{}, d.taker.Workdir, nil))

	assert.Equal(t, "taker", d.content(t))
}

func TestGiveBack_WhatFailsIsTriedAgain(
	t *testing.T,
) {
	d := newDesk(t)
	require.NoError(t, d.names.yielding(os.Rename).SetAside(models.Layout{}, d.owner))
	d.names.notPutBack = assert.AnError
	require.ErrorIs(t, d.giveBack(t, refuse), assert.AnError)
	assert.NoFileExists(t, d.name)
	d.names.notPutBack = nil

	require.NoError(t, d.giveBack(t, os.Rename))

	assert.Equal(t, "owner", d.content(t))
	assert.Equal(t, []string{d.names.folders[0], d.names.folders[0]}, d.names.putBack)
}

func TestForget(
	t *testing.T,
) {
	d := newDesk(t)
	require.NoError(t, d.names.yielding(os.Rename).SetAside(models.Layout{}, d.owner))

	require.NoError(t, Forget(d.owner.Workdir))

	assert.NoDirExists(t, filepath.Join(d.owner.Workdir, aside))
	assert.NoError(t, d.giveBack(t, refuse))
}
