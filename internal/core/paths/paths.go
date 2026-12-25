// Package paths resolves named Quiver directories from metadata, creates them
// on demand with a per-path mutex, and returns their absolute paths.
//
// Config (config.yaml) is intentionally absent — it is a file, not a directory,
// and is owned by the config package via metadata.GetConfigPath().
package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/core/metadata"
)

const HomeLock = "core.lock"

// mu stores one *sync.Mutex per absolute path, created on first access.
// Serializes concurrent directory creation for the same path.
var mu sync.Map

// ensure creates dir at path if it does not exist and returns path.
// Concurrent calls for the same path are serialized by a per-path mutex.
func ensure(
	path string,
) (string, error) {
	v, _ := mu.LoadOrStore(path, &sync.Mutex{})
	m := v.(*sync.Mutex)
	m.Lock()
	defer m.Unlock()
	if err := os.MkdirAll(path, 0o750); err != nil {
		return "", fmt.Errorf("paths: create %q: %w", path, err)
	}
	return path, nil
}

// Events returns the absolute path to the event-store directory,
// creating it if it does not exist.
func Events() (string, error) {
	return ensure(
		metadata.GetEventsPath(),
	)
}

// EventsAt returns the absolute path to the event-store directory rooted at
// homeDir instead of the process-level HOME, creating it if it does not exist.
func EventsAt(homeDir string) (string, error) {
	return ensure(
		metadata.GetEventsPathAt(homeDir),
	)
}

// Store returns the absolute path to the catalog read-model directory,
// creating it if it does not exist.
func Store() (string, error) {
	return ensure(
		metadata.GetStorePath(),
	)
}

// StoreAt returns the absolute path to the catalog read-model directory rooted at
// homeDir instead of the process-level HOME, creating it if it does not exist.
func StoreAt(homeDir string) (string, error) {
	return ensure(
		metadata.GetStorePathAt(homeDir),
	)
}

// Namespaces returns the absolute path to the namespaces directory,
// creating it if it does not exist.
func Namespaces() (string, error) {
	return ensure(
		metadata.GetNamespacesPath(),
	)
}

func NamespacesAt(homeDir string) (string, error) {
	return ensure(metadata.GetNamespacesPathAt(homeDir))
}

// Logs returns the absolute path to the logs directory,
// creating it if it does not exist.
func Logs() (string, error) {
	return ensure(
		metadata.GetLogsPath(),
	)
}

// LogsAt returns the absolute path to the logs directory rooted at homeDir
// instead of the process-level HOME, creating it if it does not exist.
func LogsAt(homeDir string) (string, error) {
	return ensure(
		metadata.GetLogsPathAt(homeDir),
	)
}

// Self returns the absolute path to the directory holding the currently
// installed quiver.core binary — stable across versions, unlike Namespaces
// (which is per-@ref). Desktop's sidecar launcher and this daemon's own
// post-boot promotion step both read/write here.
func Self() (string, error) {
	return ensure(
		metadata.GetSelfPath(),
	)
}

// SelfAt returns the absolute path to the self-install directory rooted at
// homeDir instead of the process-level HOME, creating it if it does not exist.
func SelfAt(homeDir string) (string, error) {
	return ensure(metadata.GetSelfPathAt(homeDir))
}

func Bin() (string, error) {
	return ensure(
		metadata.GetBinPath(),
	)
}

func BinAt(
	homeDir string,
) (string, error) {
	return ensure(metadata.GetBinPathAt(homeDir))
}

// Run returns the absolute path to the arrow surface socket directory,
// creating it if it does not exist.
func Run() (string, error) {
	return ensure(
		metadata.GetRunPath(),
	)
}

// RunAt returns the absolute path to the arrow surface socket directory rooted
// at homeDir instead of the process-level HOME, creating it if it does not exist.
func RunAt(
	homeDir string,
) (string, error) {
	return ensure(
		metadata.GetRunPathAt(homeDir),
	)
}

func Downloads() (string, error) {
	return ensure(
		metadata.GetDownloadsPath(),
	)
}

func DownloadsAt(
	homeDir string,
) (string, error) {
	return ensure(
		metadata.GetDownloadsPathAt(homeDir),
	)
}

func Output() (string, error) {
	return ensure(
		metadata.GetOutputPath(),
	)
}

func OutputAt(
	homeDir string,
) (string, error) {
	return ensure(
		metadata.GetOutputPathAt(homeDir),
	)
}

func Clones() (string, error) {
	return ensure(
		metadata.GetClonesPath(),
	)
}

func ClonesAt(
	homeDir string,
) (string, error) {
	return ensure(
		metadata.GetClonesPathAt(homeDir),
	)
}

// SelfAsidePrefix names the files a self-update moves the previous binary to,
// next to the self path.
const SelfAsidePrefix = "quiver.old-"

// SweepSelfAsides removes the previous binaries earlier self-updates left in
// dir. It is best effort: a file that cannot be removed now (still running on
// Windows) is swept at the next boot.
func SweepSelfAsides(dir string) {
	stale, _ := filepath.Glob(filepath.Join(dir, SelfAsidePrefix+"*"))
	for _, path := range stale {
		_ = os.Remove(path)
	}
}
