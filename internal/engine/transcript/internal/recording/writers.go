package recording

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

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

	noted := r.label
	noted.Run, noted.Writers, noted.Dropped = r.run, writers, r.hasDropped()
	if err := note.Write(root, r.name+labelSuffix, noted); err != nil {
		return fmt.Errorf("recording: writers: %w", err)
	}
	r.label = noted
	return nil
}

func Written(
	folder string,
) (runs []string, err error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()

	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("recording: folder: %w", err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), labelSuffix) {
			continue
		}
		read, unread := note.Read[label](root, entry.Name())
		err = errors.Join(err, unread)
		if len(read.Writers) == 0 {
			continue
		}
		runs = append(runs, read.Run)
	}
	return runs, err
}
