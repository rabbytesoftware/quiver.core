package yielding

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

type names struct {
	place      string
	claimed    map[models.Claim][]string
	onPath     map[models.Claim][]string
	path       []string
	unread     error
	noFolders  error
	notPutBack error
	notDown    error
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
	_ models.Layout,
	claim models.Claim,
) (claimed []string, err error) {
	for _, folder := range n.onPath[claim] {
		if !slices.Contains(n.path, folder) {
			continue
		}
		claimed = append(claimed, folder)
	}
	return claimed, n.noFolders
}

func (n *names) TakeDown(
	_ context.Context,
	folder string,
) error {
	n.path = slices.DeleteFunc(n.path, func(entry string) bool { return entry == folder })
	return n.notDown
}

func (n *names) PutBack(
	_ context.Context,
	folder string,
) error {
	if n.notPutBack != nil {
		return n.notPutBack
	}
	n.path = append(n.path, folder)
	return nil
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
		names: &names{place: place, claimed: map[models.Claim][]string{owner: {}}, onPath: map[models.Claim][]string{}},
	}
	d.names.claimed[owner] = []string{d.name}
	d.exposeFolder(t, owner, "tool.exe")
	d.write(t, "owner")
	return d
}

func (d desk) exposeFolder(
	t *testing.T,
	claim models.Claim,
	command string,
) (folder string) {
	t.Helper()
	folder = filepath.Join(claim.Workdir, strings.TrimSuffix(strings.ToLower(command), ".exe"))
	require.NoError(t, os.MkdirAll(folder, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(folder, command), nil, 0o600))
	d.names.onPath[claim] = append(d.names.onPath[claim], folder)
	d.names.path = append(d.names.path, folder)
	return folder
}

func (d desk) write(
	t *testing.T,
	content string,
) {
	t.Helper()
	require.NoError(t, os.WriteFile(d.name, []byte(content), 0o600))
}

func (d desk) link() {
	target := filepath.Join(d.owner.Workdir, "target")
	if err := errors.Join(os.Rename(d.name, target), os.Symlink(target, d.name)); err != nil {
		panic(err)
	}
}

func (d desk) scribble() {
	folder := filepath.Join(d.owner.Workdir, aside)
	if err := errors.Join(os.MkdirAll(folder, 0o750), os.WriteFile(filepath.Join(folder, notesFile), []byte("{"), 0o600)); err != nil {
		panic(err)
	}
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
		rename func(
			from string,
			to string,
		) error
		fails bool
	}{
		{"nothing is claimed", func(d *desk) { d.names.claimed, d.names.path = nil, nil }, refuse, false},
		{"the names can't be read", func(d *desk) { d.names.unread = assert.AnError }, os.Rename, true},
		{"the folders can't be read", func(d *desk) { d.names.noFolders = assert.AnError }, os.Rename, true},
		{"a folder can't be noted", func(d *desk) { d.names.onPath[d.owner], d.names.path = []string{"nowhere"}, []string{"nowhere"} }, os.Rename, true},
		{"a folder can't be taken off the path", func(d *desk) { d.names.notDown = assert.AnError }, os.Rename, true},
		{"what was noted can't be read", func(d *desk) { d.scribble() }, os.Rename, true},
		{"a name can't be moved", func(d *desk) { d.link() }, refuse, true},
		{"no folder can be made", func(d *desk) {
			d.owner.Workdir = filepath.Join(d.name, "in a file")
			d.names.claimed[d.owner] = []string{d.name}
		}, os.Rename, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := newDesk(t)
			tc.change(&d)

			err := d.names.yielding(tc.rename).SetAside(t.Context(), models.Layout{}, d.owner)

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
		change  func(d desk)
		content string
		fails   bool
	}{
		{"the name is free", func(desk) {}, "owner", false},
		{"one it may be taken from holds it", func(d desk) {
			d.names.claimed[d.taker] = []string{d.name}
			d.write(t, "taker")
		}, "owner", false},
		{"the one that holds it has no folder to keep it in", func(d desk) {
			d.names.claimed[d.taker] = []string{d.name}
			d.write(t, "taker")
			require.NoError(t, os.WriteFile(filepath.Join(d.taker.Workdir, aside), nil, 0o600))
		}, "taker", true},
		{"somebody else holds it", func(d desk) { d.write(t, "stranger") }, "stranger", true},
		{"who holds it can't be read", func(d desk) {
			d.names.unread = assert.AnError
			d.write(t, "stranger")
		}, "stranger", true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := newDesk(t)
			require.NoError(t, d.names.yielding(os.Rename).SetAside(t.Context(), models.Layout{}, d.owner))
			require.NoFileExists(t, d.name)
			tc.change(d)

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
	require.NoError(t, yielding.SetAside(t.Context(), models.Layout{}, d.owner))
	d.names.claimed[d.taker] = []string{d.name}
	d.write(t, "taker")
	require.NoError(t, d.giveBack(t, os.Rename, d.taker))
	require.Equal(t, "owner", d.content(t))

	require.NoError(t, yielding.SetAside(t.Context(), models.Layout{}, d.owner))
	require.NoError(t, yielding.GiveBack(t.Context(), models.Layout{}, d.taker.Workdir, nil))

	assert.Equal(t, "taker", d.content(t))
}

func TestGiveBack_WhatFailsIsTriedAgain(
	t *testing.T,
) {
	d := newDesk(t)
	folder := d.names.path[0]
	d.link()
	require.NoError(t, d.names.yielding(os.Rename).SetAside(t.Context(), models.Layout{}, d.owner))
	d.names.notPutBack = assert.AnError
	require.ErrorIs(t, d.giveBack(t, refuse), assert.AnError)
	assert.NoFileExists(t, d.name)
	assert.Empty(t, d.names.path)
	d.names.notPutBack = nil

	require.NoError(t, d.giveBack(t, os.Rename))
	require.NoError(t, d.giveBack(t, os.Rename))

	assert.Equal(t, "owner", d.content(t))
	assert.Equal(t, []string{folder}, d.names.path)
}

func TestGiveBack_WhatIsKeptCannotBeListed(
	t *testing.T,
) {
	testCases := []struct {
		name string
		file func(workdir string) string
	}{
		{"what holds the names of a place", func(workdir string) string { return filepath.Join(workdir, aside, "1") }},
		{"what holds one name", func(workdir string) string { return filepath.Join(workdir, aside, "1", "kept") }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := newDesk(t)
			file := tc.file(d.owner.Workdir)
			require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o750))
			require.NoError(t, os.WriteFile(file, nil, 0o600))

			assert.Error(t, d.giveBack(t, os.Rename))
		})
	}
}

func TestSetAside_InAFolderWithSignsAPatternWouldRead(
	t *testing.T,
) {
	d := newDesk(t)
	d.owner.Workdir = filepath.Join(d.owner.Workdir, "[home")
	require.NoError(t, os.Mkdir(d.owner.Workdir, 0o750))
	d.names.claimed[d.owner] = []string{d.name}

	require.NoError(t, d.names.yielding(os.Rename).SetAside(t.Context(), models.Layout{}, d.owner))
	require.NoFileExists(t, d.name)
	require.NoError(t, d.giveBack(t, os.Rename))

	assert.Equal(t, "owner", d.content(t))
}

func TestForget(
	t *testing.T,
) {
	d := newDesk(t)
	require.NoError(t, d.names.yielding(os.Rename).SetAside(t.Context(), models.Layout{}, d.owner))

	require.NoError(t, Forget(d.owner.Workdir))

	assert.NoDirExists(t, filepath.Join(d.owner.Workdir, aside))
	assert.NoError(t, d.giveBack(t, refuse))
}

func TestGiveBack_AFailureIsNotTakenForANameThatIsHeld(
	t *testing.T,
) {
	d := newDesk(t)
	d.link()
	require.NoError(t, d.names.yielding(os.Rename).SetAside(t.Context(), models.Layout{}, d.owner))
	d.write(t, "stranger")
	d.names.notPutBack = assert.AnError

	err := d.giveBack(t, os.Rename)

	require.ErrorIs(t, err, assert.AnError)
	require.NotErrorIs(t, err, ErrTaken)
	d.names.notPutBack = nil
	assert.ErrorIs(t, d.giveBack(t, os.Rename), ErrTaken)
}
