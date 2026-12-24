package vault

import (
	"context"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

const (
	stableRow  = domain.Namespace("github.com/u/r@stable")
	nightlyRow = domain.Namespace("github.com/u/r@nightly")
	betaRow    = domain.Namespace("github.com/u/r@beta")
	saveFile   = "world.sav"
)

func openVault(
	t *testing.T,
	namespacesPath string,
	rows ...domain.Namespace,
) Vault {
	t.Helper()
	v := openVaultBeforeStart(t, namespacesPath)
	require.NoError(t, v.KeepFolders(context.Background(), rows))
	return v
}

func openVaultBeforeStart(
	t *testing.T,
	namespacesPath string,
) Vault {
	t.Helper()
	v, err := New(t.TempDir(), namespacesPath, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	return v
}

func workDirWithSave(
	t *testing.T,
	v Vault,
	ns domain.Namespace,
) string {
	t.Helper()
	dir, err := v.WorkDir(context.Background(), ns)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, saveFile), []byte(ns), 0o600))
	return dir
}

func requireSaveOf(
	t *testing.T,
	dir string,
	ns domain.Namespace,
) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, saveFile))
	require.NoError(t, err)
	require.Equal(t, ns.String(), string(got))
}

func writeFolderRecord(
	t *testing.T,
	namespacesPath string,
	folders string,
) {
	t.Helper()
	writeFile(t, filepath.Join(namespacesPath, "folders.json"), `{"version": 1, "folders": `+folders+`}`)
}

func writeFile(
	t *testing.T,
	path string,
	content string,
) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func readFolderRecord(
	t *testing.T,
	namespacesPath string,
) string {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(namespacesPath, "folders.json"))
	require.NoError(t, err)
	return string(got)
}

func recordedRows(
	t *testing.T,
	namespacesPath string,
) map[domain.Namespace]folderrecord.Entry {
	t.Helper()
	folders, err := folderrecord.New(namespacesPath).Read()
	require.NoError(t, err)
	return folders.Rows
}

func blockRecord(
	t *testing.T,
	namespacesPath string,
) func() {
	t.Helper()
	lock := filepath.Join(namespacesPath, "folders.json.lock")
	require.NoError(t, os.RemoveAll(lock))
	require.NoError(t, os.Mkdir(lock, 0o700))
	return func() { require.NoError(t, os.Remove(lock)) }
}

func makeFolders(
	t *testing.T,
	parent string,
	names []string,
) {
	t.Helper()
	for _, name := range names {
		require.NoError(t, os.MkdirAll(filepath.Join(parent, name), 0o700))
	}
}

func TestWorkDir_UsualNameTaken(
	t *testing.T,
) {
	tests := []struct {
		name     string
		record   string
		onDisk   []string
		row      domain.Namespace
		wantName string
	}{
		{
			name:     "nothing recorded",
			record:   `{}`,
			row:      stableRow,
			wantName: "r@stable",
		},
		{
			name:     "a row in the folder of another",
			record:   `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}`,
			onDisk:   []string{"r@stable"},
			row:      nightlyRow,
			wantName: "r@stable",
		},
		{
			name:     "the first free name",
			record:   `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}`,
			onDisk:   []string{"r@stable"},
			row:      stableRow,
			wantName: "r@stable~2",
		},
		{
			name:     "a taken folder that is not on disk",
			record:   `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}`,
			row:      stableRow,
			wantName: "r@stable~2",
		},
		{
			name: "free names that others took",
			record: `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"},
				"github.com/u/r@beta": {"folder": "github.com/u/r@stable~2"}}`,
			onDisk:   []string{"r@stable", "r@stable~3"},
			row:      stableRow,
			wantName: "r@stable~4",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()
			writeFolderRecord(t, nsDir, tt.record)
			makeFolders(t, filepath.Join(nsDir, "github.com", "u"), tt.onDisk)

			first, err := openVault(t, nsDir).WorkDir(context.Background(), tt.row)
			require.NoError(t, err)
			again, err := openVault(t, nsDir).WorkDir(context.Background(), tt.row)
			require.NoError(t, err)

			want := filepath.Join(nsDir, "github.com", "u", tt.wantName)
			assert.Equal(t, []string{want, want}, []string{first, again})
		})
	}
}

func TestVault_UnreadableFolderRecord_HandsOutAndDeletesNothing(
	t *testing.T,
) {
	tests := []struct {
		name   string
		record string
	}{
		{name: "cut short", record: `{"version": 1, "folders": {"github.com/u/r@nightly": {"fol`},
		{name: "empty", record: ``},
		{
			name:   "a folder outside",
			record: `{"version": 1, "folders": {"github.com/u/r@stable": {"folder": "../../elsewhere"}}}`,
		},
		{
			name:   "the folder of a whole user",
			record: `{"version": 1, "folders": {"github.com/u/r@stable": {"folder": "github.com/u"}}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			dir := workDirWithSave(t, v, stableRow)
			other := workDirWithSave(t, v, "github.com/u/other@stable")
			writeFile(t, filepath.Join(nsDir, "folders.json"), tt.record)

			_, workDirErr := v.WorkDir(ctx, stableRow)
			require.ErrorIs(t, workDirErr, ErrFoldersUnreadable)
			require.NoError(t, v.PutArrow(ctx, stableRow, testManifest))
			require.ErrorIs(t, v.Rehome(ctx, stableRow, nightlyRow), ErrFoldersUnreadable)
			require.ErrorIs(t, v.DeleteWorkDir(ctx, stableRow), ErrFoldersUnreadable)
			_, collectionErr := v.PutCollection(ctx, stableRow, &domain.Collection{Namespace: stableRow})
			require.ErrorIs(t, collectionErr, ErrFoldersUnreadable)

			requireSaveOf(t, dir, stableRow)
			requireSaveOf(t, other, "github.com/u/other@stable")
			assert.Equal(t, tt.record, readFolderRecord(t, nsDir))
		})
	}
}

func TestWorkDir_FreeNameThatCannotBeRecorded_IsNotHandedOut(
	t *testing.T,
) {
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(context.Background(), stableRow, nightlyRow))
	blockRecord(t, nsDir)

	_, err := v.WorkDir(context.Background(), stableRow)

	require.Error(t, err)
	assert.NoDirExists(t, filepath.Join(nsDir, "github.com", "u", "r@stable~2"))
}

func TestWorkDir_FreeNameThatCannotBeLookedUp_EndsWithAnError(
	t *testing.T,
) {
	if goruntime.GOOS == "windows" {
		t.Skip("windows reports a file in the way as a missing folder")
	}
	nsDir := t.TempDir()
	writeFolderRecord(t, nsDir, `{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}`)
	require.NoError(t, os.WriteFile(filepath.Join(nsDir, "github.com"), nil, 0o600))

	_, err := openVault(t, nsDir).WorkDir(context.Background(), stableRow)

	assert.ErrorContains(t, err, "look for a free folder name")
}

func TestWorkDir_FolderOfAnotherSpelling(
	t *testing.T,
) {
	nsDir := t.TempDir()
	sameFolder := caseInsensitive(t, nsDir)
	v := openVault(t, nsDir)
	workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(context.Background(), stableRow, nightlyRow))

	other, err := v.WorkDir(context.Background(), "github.com/U/r@stable")
	require.NoError(t, err)

	want := map[bool]string{true: "r@stable~2", false: "r@stable"}[sameFolder]
	assert.Equal(t, filepath.Join(nsDir, "github.com", "U", want), other)
	assert.NoFileExists(t, filepath.Join(other, saveFile))
}

func TestWorkDir_LegacyFolderOfAnother_IsNotTakenOver(
	t *testing.T,
) {
	nsDir := t.TempDir()
	row := domain.Namespace("github.com/u/r@release/1.0")
	legacy := filepath.Join(nsDir, "github.com", "u", "r@release", "1.0")
	require.NoError(t, os.MkdirAll(legacy, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(legacy, saveFile), []byte(row), 0o600))
	v := openVault(t, nsDir, row)
	require.NoError(t, v.Rehome(context.Background(), row, nightlyRow))

	moved, err := v.WorkDir(context.Background(), nightlyRow)
	require.NoError(t, err)
	added, err := v.WorkDir(context.Background(), row)
	require.NoError(t, err)

	assert.Equal(t, legacy, moved)
	assert.NotEqual(t, legacy, added)
	requireSaveOf(t, legacy, row)
}

func TestDeleteWorkDir_RecordLostAfterASwitch_KeepsTheFilesOfTheOther(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow))
	record := filepath.Join(nsDir, "folders.json")
	require.NoError(t, os.Remove(record))
	restarted := openVaultBeforeStart(t, nsDir)

	_, err := restarted.WorkDir(ctx, stableRow)
	require.ErrorIs(t, err, ErrFoldersUnreadable)
	require.ErrorIs(t, restarted.DeleteWorkDir(ctx, stableRow), ErrFoldersUnreadable)
	require.NoError(t, os.Rename(record+".bak", record))

	assert.Equal(t, []string{dir, dir + "~2"}, dirsOf(t, restarted, nightlyRow, stableRow))
	requireSaveOf(t, dir, stableRow)
}

func TestWorkDir_LegacyFolderBesideAUsualNameThatIsTaken_IsLeftAlone(
	t *testing.T,
) {
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	row := domain.Namespace("github.com/u/r@release/1.0")
	usual := workDirWithSave(t, v, row)
	require.NoError(t, v.Rehome(context.Background(), row, nightlyRow))
	legacy := filepath.Join(nsDir, "github.com", "u", "r@release", "1.0")
	require.NoError(t, os.MkdirAll(legacy, 0o700))
	writeFile(t, filepath.Join(legacy, saveFile), "somebody else's")

	added, err := v.WorkDir(context.Background(), row)

	require.NoError(t, err)
	assert.Equal(t, usual+"~2", added)
}

func TestDeleteWorkDir_NameThatIsNoFolderOfOneArrow_DeletesNothing(
	t *testing.T,
) {
	for _, ns := range []domain.Namespace{"github.com/u/..", "folders.json/u/r@stable"} {
		t.Run(ns.String(), func(t *testing.T) {
			v := openVault(t, t.TempDir())
			dir := workDirWithSave(t, v, stableRow)

			require.ErrorIs(t, v.DeleteWorkDir(context.Background(), ns), ErrInvalidNamespace)
			_, err := v.WorkDir(context.Background(), ns)
			require.ErrorIs(t, err, ErrInvalidNamespace)

			requireSaveOf(t, dir, stableRow)
		})
	}
}

func TestPutArrow_MakesAndRecordsNoFolder(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	require.NoError(t, v.Rehome(ctx, stableRow, nightlyRow))
	before := readFolderRecord(t, nsDir)

	require.NoError(t, v.PutArrow(ctx, stableRow, testManifest))

	assert.NoDirExists(t, dir+"~2")
	assert.Equal(t, before, readFolderRecord(t, nsDir))
}

type racedRecord struct {
	folderrecord.FolderRecord
	before func()
}

func (r *racedRecord) Change(
	change func(folders *folderrecord.Folders) (bool, error),
) error {
	r.before()
	return r.FolderRecord.Change(change)
}

func TestDeleteWorkDir_FolderGivenAwayInBetween_IsKept(
	t *testing.T,
) {
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	v.(*store).folders = &racedRecord{
		FolderRecord: folderrecord.New(nsDir),
		before: func() {
			writeFile(t, filepath.Join(nsDir, "folders.json"),
				`{"version": 1, "revision": 9, "nested_kept": true, "folders":
					{"github.com/u/r@nightly": {"folder": "github.com/u/r@stable"}}}`)
		},
	}

	require.NoError(t, v.DeleteWorkDir(context.Background(), stableRow))

	requireSaveOf(t, dir, stableRow)
}

type callOrder struct {
	mu    sync.Mutex
	calls []string
}

func (o *callOrder) add(
	call string,
) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.calls = append(o.calls, call)
}

func workBeside(
	t *testing.T,
	v Vault,
	work func(v Vault) error,
	order *callOrder,
) *sync.WaitGroup {
	t.Helper()
	waiting := &sync.WaitGroup{}
	waiting.Go(func() {
		assert.NoError(t, work(v))
		order.add("this process")
	})
	return waiting
}

func TestFolderLocks_HoldBetweenProcesses(
	t *testing.T,
) {
	tests := []struct {
		name string
		work func(v Vault) error
	}{
		{name: "a switch", work: func(v Vault) error { return v.Rehome(context.Background(), stableRow, nightlyRow) }},
		{name: "a removal", work: func(v Vault) error { return v.DeleteWorkDir(context.Background(), stableRow) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nsDir := t.TempDir()
			v := openVault(t, nsDir)
			release, err := folderrecord.New(nsDir).Hold(stableRow)
			require.NoError(t, err)
			order := &callOrder{}
			waiting := workBeside(t, v, tt.work, order)

			order.add("the other process")
			release()
			waiting.Wait()

			assert.Equal(t, []string{"the other process", "this process"}, order.calls)
		})
	}
}

func TestFolderLocks_ThatCannotBeTaken_ChangeNothing(
	t *testing.T,
) {
	ctx := context.Background()
	nsDir := t.TempDir()
	v := openVault(t, nsDir)
	dir := workDirWithSave(t, v, stableRow)
	writeFile(t, filepath.Join(nsDir, "folders.json.locks"), "")

	require.ErrorContains(t, v.Rehome(ctx, stableRow, nightlyRow), "hold")
	require.ErrorContains(t, v.DeleteWorkDir(ctx, stableRow), "hold")

	assert.Equal(t, []string{dir}, dirsOf(t, v, stableRow))
	requireSaveOf(t, dir, stableRow)
}

type watchedRecord struct {
	folderrecord.FolderRecord
	onRead func()
}

func (r *watchedRecord) Read() (folderrecord.Folders, error) {
	r.onRead()
	return r.FolderRecord.Read()
}

func TestWorkDir_WaitsForARemovalOfTheSameRow(
	t *testing.T,
) {
	nsDir := t.TempDir()
	s := openVault(t, nsDir).(*store)
	isFree := []bool{}
	s.folders = &watchedRecord{
		FolderRecord: folderrecord.New(nsDir),
		onRead:       func() { isFree = append(isFree, s.folderLock(stableRow).TryLock()) },
	}

	workDirWithSave(t, s, stableRow)

	assert.Equal(t, []bool{false}, isFree)
}
