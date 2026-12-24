package errors

import (
	"errors"
	"io/fs"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

func Describe(
	err error,
) (code, sentence string, detail map[string]any) {
	named := namedErrorOf(err)
	return named.code, sentenceOf(named, err), detailOf(err)
}

func namedErrorOf(
	err error,
) namedError {
	table := namedErrors()
	position := slices.IndexFunc(table, func(named namedError) bool { return errors.Is(err, named.cause) })
	if position < 0 {
		return namedError{code: "internal", sentence: constantSentence("internal error")}
	}
	return table[position]
}

func namedErrors() []namedError {
	return []namedError{
		{ErrServiceFailed, "service_failed", nil},
		{ErrExtensionRemovalFailed, "extension_removal_failed", nil},
		{ErrDependencyFailed, "dependency_failed", nil},
		{ErrExtensionParentMissing, "extension_parent_missing", nil},
		{ErrExtensionNotAccepted, "extension_not_accepted", nil},
		{ErrVersionNeeded, "version_needed", nil},
		{ErrArrowRunning, "arrow_running", nil},
		{ErrMethodRunning, "method_running", nil},
		{ErrDownloadNotFound, "download_not_found", nil},
		{ErrDownloadAlreadyInstalling, "download_already_installing", nil},
		{ErrDownloadFinished, "download_finished", nil},
		{ErrDownloadNotFront, "download_not_front", nil},
		{ErrDownloadFailed, "download_failed", downloadFailedSentence},
		{ErrChecksumMismatch, "checksum_mismatch", nil},
		{ErrReleaseMoved, "release_moved", nil},
		{ErrStepFailed, "step_failed", nil},
		{ErrInterrupted, "interrupted", nil},
		{ErrOutputNotFound, "output_not_found", nil},
		{ErrSearchWordsRequired, "search_words_required", nil},
		{ErrNotFound, "not_found", nil},
		{ErrAlreadyExists, "already_exists", nil},
		{ErrStateViolation, "state_violation", stateViolationSentence},
		{ErrMethodNotFound, "method_not_found", nil},
		{ErrFetchFailed, "fetch_failed", nil},
		{ErrInvalidNamespace, "invalid_namespace", nil},
		{ErrDependentsExist, "dependents_exist", nil},
		{ErrPlatformNotSupported, "platform_not_supported", constantSentence("no target for the current platform")},
		{ErrMissingVariable, "missing_variable", nil},
		{ErrReservedVariable, "reserved_variable", error.Error},
		{ErrInvalidConfig, "invalid_config", error.Error},
		{ErrInvalidManifest, "invalid_manifest", nil},
		{ErrChannelNotFound, "channel_not_found", error.Error},
		{deptree.ErrCyclicDependency, "cyclic_dependency", constantSentence("cyclic dependency")},
		{ErrInvalidPairingCode, "invalid_pairing_code", nil},
		{ErrUnauthorized, "unauthorized", nil},
		{ErrNoSurface, "no_surface", nil},
		{ErrExecutionSuperseded, "execution_superseded", constantSentence("internal error")},
	}
}

func sentenceOf(
	named namedError,
	err error,
) string {
	if named.sentence == nil {
		return named.cause.Error()
	}
	return named.sentence(err)
}

func constantSentence(
	text string,
) func(error) string {
	return func(error) string {
		return text
	}
}

func stateViolationSentence(
	err error,
) string {
	if violation, ok := errors.AsType[*StateViolationError](err); ok {
		return violation.Error()
	}
	return ErrStateViolation.Error()
}

func downloadFailedSentence(
	err error,
) string {
	if refused, ok := errors.AsType[*fs.PathError](err); ok {
		return ErrDownloadFailed.Error() + ": " + refused.Err.Error()
	}
	return ErrDownloadFailed.Error()
}

func detailOf(
	err error,
) map[string]any {
	if detailed, ok := errors.AsType[detailedError](err); ok {
		return detailed.Detail()
	}
	return nil
}
