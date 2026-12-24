package folderrecord_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/folderrecord"
)

func givenFolders() folderrecord.Folders {
	return folderrecord.Folders{
		Rows: movedRow(),
		Removals: []folderrecord.Removal{
			{Folder: "h/u/r@c", Row: "h/u/r@c"},
			{Folder: "h/u/r@d", Row: "h/u/r@d", Unproven: true},
		},
	}
}

func TestFolders_All(
	t *testing.T,
) {
	assert.ElementsMatch(t, []string{"h/u/r@a", "h/u/r@c", "h/u/r@d"}, givenFolders().All())
}

func TestFolders_OrderedFor(
	t *testing.T,
) {
	removal, isOrdered := givenFolders().OrderedFor("h/u/r@c")
	assert.True(t, isOrdered)
	assert.Equal(t, folderrecord.Removal{Folder: "h/u/r@c", Row: "h/u/r@c"}, removal)

	_, isUnprovenOrdered := givenFolders().OrderedFor("h/u/r@d")
	assert.False(t, isUnprovenOrdered)
}

func TestFolders_Change(
	t *testing.T,
) {
	tests := []struct {
		name   string
		change func(folders *folderrecord.Folders)
		want   func(folders *folderrecord.Folders)
	}{
		{
			name:   "a folder that had to go is given again",
			change: func(folders *folderrecord.Folders) { folders.Give("h/u/r@c", folderrecord.Entry{Folder: "h/u/r@c"}) },
			want: func(folders *folderrecord.Folders) {
				folders.Rows["h/u/r@c"] = folderrecord.Entry{Folder: "h/u/r@c"}
				folders.Removals = folders.Removals[1:]
			},
		},
		{
			name: "another removal",
			change: func(folders *folderrecord.Folders) {
				folders.Order(folderrecord.Removal{Folder: "h/u/r@e", Row: "h/u/r@e"})
			},
			want: func(folders *folderrecord.Folders) {
				folders.Removals = append(folders.Removals, folderrecord.Removal{Folder: "h/u/r@e", Row: "h/u/r@e"})
			},
		},
		{
			name:   "a removal of the folder of a row",
			change: func(folders *folderrecord.Folders) { folders.Order(folderrecord.Removal{Folder: "h/u/r@a", Row: rowA}) },
			want:   func(*folderrecord.Folders) {},
		},
		{
			name: "a removal that was ordered before",
			change: func(folders *folderrecord.Folders) {
				folders.Order(folderrecord.Removal{Folder: "h/u/r@c", Row: "h/u/r@c"})
			},
			want: func(*folderrecord.Folders) {},
		},
		{
			name:   "a removal that is done",
			change: func(folders *folderrecord.Folders) { folders.Forget("h/u/r@d") },
			want:   func(folders *folderrecord.Folders) { folders.Removals = folders.Removals[:1] },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, want := givenFolders(), givenFolders()
			tt.want(&want)

			tt.change(&got)

			assert.Equal(t, want, got)
		})
	}
}

func TestFolders_Drop(
	t *testing.T,
) {
	const row = domain.Namespace("github.com/u/r@nightly")
	folder := "github.com/u/r@stable"
	tests := []struct {
		name    string
		rows    map[domain.Namespace]folderrecord.Entry
		removal folderrecord.Removal
		want    map[domain.Namespace]folderrecord.Entry
	}{
		{
			name:    "the row's own folder",
			rows:    map[domain.Namespace]folderrecord.Entry{},
			removal: folderrecord.Removal{Folder: folder, Row: row, MovedFrom: "github.com/u/r@stable"},
			want:    map[domain.Namespace]folderrecord.Entry{row: {Folder: folder, MovedFrom: "github.com/u/r@stable"}},
		},
		{
			name:    "the row has another one",
			rows:    map[domain.Namespace]folderrecord.Entry{row: {Folder: "github.com/u/r@beta"}},
			removal: folderrecord.Removal{Folder: folder, Row: row},
			want:    map[domain.Namespace]folderrecord.Entry{row: {Folder: "github.com/u/r@beta"}},
		},
		{
			name:    "nobody knows whether it was the row's",
			rows:    map[domain.Namespace]folderrecord.Entry{},
			removal: folderrecord.Removal{Folder: folder, Row: row, Unproven: true},
			want:    map[domain.Namespace]folderrecord.Entry{},
		},
		{
			name:    "a row without a version",
			rows:    map[domain.Namespace]folderrecord.Entry{},
			removal: folderrecord.Removal{Folder: "github.com/u/r", Row: "github.com/u/r"},
			want:    map[domain.Namespace]folderrecord.Entry{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folders := folderrecord.Folders{Rows: tt.rows, Removals: []folderrecord.Removal{tt.removal}}

			folders.Drop(tt.removal)

			assert.Equal(t, folderrecord.Folders{Rows: tt.want, Removals: []folderrecord.Removal{}}, folders)
		})
	}
}
