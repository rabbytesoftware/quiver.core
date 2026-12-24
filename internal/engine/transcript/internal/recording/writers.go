package recording

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/note"
)

func (r *recording) Writers() []domainRuntime.ProcessID {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.label.Writers
}

func (r *recording) NoteWriters(
	writers []domainRuntime.ProcessID,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if slices.Equal(r.label.Writers, writers) {
		return nil
	}

	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()

	r.label.Run, r.label.Writers = r.run, writers
	return note.Write(root, r.name+labelSuffix, r.label)
}

func Written(
	folder string,
) (runs []string) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()

	labels, _ := filepath.Glob(filepath.Join(folder, "*"+labelSuffix))
	for _, path := range labels {
		read, err := note.Read[label](root, filepath.Base(path))
		if err != nil || len(read.Writers) == 0 {
			continue
		}
		runs = append(runs, read.Run)
	}
	return runs
}
