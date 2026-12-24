package folderrecord_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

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
