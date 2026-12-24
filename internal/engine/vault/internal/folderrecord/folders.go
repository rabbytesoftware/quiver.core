package folderrecord

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Folders struct {
	Rows     map[domain.Namespace]Entry
	Removals []Removal
	IsNew    bool
}

func (f Folders) All() []string {
	all := make([]string, 0, len(f.Rows)+len(f.Removals))
	for _, entry := range f.Rows {
		all = append(all, entry.Folder)
	}
	for _, removal := range f.Removals {
		all = append(all, removal.Folder)
	}
	return all
}

func (f Folders) OrderedFor(
	ns domain.Namespace,
) (removal Removal, isOrdered bool) {
	i := slices.IndexFunc(f.Removals, func(removal Removal) bool { return removal.Row == ns && !removal.Unproven })
	if i < 0 {
		return Removal{}, false
	}
	return f.Removals[i], true
}

func (f *Folders) Give(
	ns domain.Namespace,
	entry Entry,
) {
	f.Forget(entry.Folder)
	f.Rows[ns] = entry
}

func (f *Folders) Order(
	removal Removal,
) {
	if slices.Contains(f.All(), removal.Folder) {
		return
	}
	f.Removals = append(f.Removals, removal)
}

func (f *Folders) Forget(
	folder string,
) {
	f.Removals = slices.DeleteFunc(f.Removals, func(removal Removal) bool { return removal.Folder == folder })
}

func (f *Folders) Drop(
	removal Removal,
) {
	f.Forget(removal.Folder)
	_, hasFolder := f.Rows[removal.Row]
	isUnowned := hasFolder || removal.Unproven || !IsVersionFolder(removal.Folder)
	if isUnowned {
		return
	}
	f.Rows[removal.Row] = Entry{Folder: removal.Folder, MovedFrom: removal.MovedFrom}
}
