package errors

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound             = errors.New("not found")
	ErrAlreadyExists        = errors.New("already exists")
	ErrStateViolation       = errors.New("state violation")
	ErrMethodNotFound       = errors.New("method not found")
	ErrFetchFailed          = errors.New("fetch failed")
	ErrInvalidNamespace     = errors.New("invalid namespace")
	ErrDependentsExist      = errors.New("other arrows depend on this arrow")
	ErrInvalidManifest      = errors.New("invalid manifest")
	ErrPlatformNotSupported = errors.New("platform not supported")
	ErrMissingVariable      = errors.New("required variable not provided")
	ErrReservedVariable     = errors.New("variable is reserved by quiver and cannot be set")
	ErrExecutionSuperseded  = errors.New("execution superseded")
	ErrInvalidConfig        = errors.New("invalid config")
	ErrInvalidPairingCode   = errors.New("invalid or expired pairing code")
	ErrUnauthorized         = errors.New("unauthorized")
	ErrChannelNotFound      = errors.New("channel not found")
	ErrNoSurface            = errors.New("arrow has no open surface")
	ErrNoApp                = errors.New("the arrow installed no app that could be started")

	ErrDownloadNotFound          = errors.New("download not found")
	ErrDownloadAlreadyInstalling = errors.New("download is already installing")
	ErrDownloadFinished          = errors.New("download has already ended")
	ErrDownloadNotFront          = errors.New("download is not at the front of the queue")
	ErrDownloadFailed            = errors.New("a file could not be downloaded")
	ErrChecksumMismatch          = errors.New("a file is not the one the manifest names")
	ErrReleaseMoved              = errors.New("the version changed while it was downloaded")
	ErrStepFailed                = errors.New("a step of the arrow failed")
	ErrDependencyFailed          = errors.New("a dependency could not be installed")
	ErrPortTaken                 = errors.New("port is already in use")
	ErrInterrupted               = errors.New("quiver stopped while the steps ran")
	ErrExtensionParentMissing    = errors.New("the arrow this extends is not installed")
	ErrExtensionNotAccepted      = errors.New("the arrow this extends does not accept it")
	ErrExtensionRemovalFailed    = errors.New("an extension could not be removed")
	ErrVersionNeeded             = errors.New("other arrows need this version")
	ErrArrowRunning              = errors.New("arrow is running")
	ErrArrowInstalled            = errors.New("still installed, uninstall first")
	ErrMethodRunning             = errors.New("another method is already running beside the arrow")
	ErrServiceFailed             = errors.New("a service of the arrow could not be started")
	ErrOutputNotFound            = errors.New("method has no output")
	ErrProgramLeft               = errors.New("a program of the last run still runs")
	ErrStateUnreadable           = errors.New("the state of this arrow can't be read; remove the arrow and add it again")
	ErrSearchWordsRequired       = errors.New("searching inside an arrow needs words")
	ErrWorkDirUnavailable        = errors.New("the folder of the arrow can't be used")
)

// StateViolationError describes an operation rejected because the arrow was in
// the wrong state. It satisfies errors.Is(err, ErrStateViolation), so existing
// sentinel checks and HTTP mapping keep working, while carrying the current
// state for a clearer message.
type StateViolationError struct {
	Op    string // the attempted operation (install, run, stop, uninstall, …)
	State string // the arrow's current state
}

// NewStateViolation builds a StateViolationError for op against state.
func NewStateViolation(op, state string) *StateViolationError {
	return &StateViolationError{Op: op, State: state}
}

func (e *StateViolationError) Error() string {
	if e.State == "" || e.State == "absent" {
		return fmt.Sprintf("cannot %s: arrow is not installed", e.Op)
	}
	return fmt.Sprintf("cannot %s: arrow is %s", e.Op, e.State)
}

func (e *StateViolationError) Unwrap() error { return ErrStateViolation }
