package errors

import (
	"errors"
	"io/fs"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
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
		return namedError{code: CodeInternal, sentence: constantSentence("internal error")}
	}
	return table[position]
}

func namedErrors() []namedError {
	return []namedError{
		{ErrServiceFailed, CodeServiceFailed, nil},
		{ErrExtensionRemovalFailed, CodeExtensionRemovalFailed, nil},
		{ErrProgramLeft, CodeProgramLeft, programLeftSentence},
		{ErrDependencyFailed, CodeDependencyFailed, nil},
		{ErrExtensionParentMissing, CodeExtensionParentMissing, nil},
		{ErrExtensionNotAccepted, CodeExtensionNotAccepted, nil},
		{ErrVersionNeeded, CodeVersionNeeded, nil},
		{ErrArrowRunning, CodeArrowRunning, nil},
		{ErrArrowInstalled, CodeArrowInstalled, arrowInstalledSentence},
		{ErrMethodRunning, CodeMethodRunning, nil},
		{ErrDownloadNotFound, CodeDownloadNotFound, nil},
		{ErrDownloadAlreadyInstalling, CodeDownloadAlreadyInstalling, nil},
		{ErrDownloadFinished, CodeDownloadFinished, nil},
		{ErrDownloadNotFront, CodeDownloadNotFront, nil},
		{ErrDownloadFailed, CodeDownloadFailed, downloadFailedSentence},
		{ErrChecksumMismatch, CodeChecksumMismatch, nil},
		{ErrReleaseMoved, CodeReleaseMoved, nil},
		{ErrStateUnreadable, CodeStateUnreadable, nil},
		{ErrStepFailed, CodeStepFailed, nil},
		{ErrInterrupted, CodeInterrupted, nil},
		{ErrOutputNotFound, CodeOutputNotFound, outputNotFoundSentence},
		{ErrSearchWordsRequired, CodeSearchWordsRequired, nil},
		{ErrNotFound, CodeNotFound, nil},
		{ErrAlreadyExists, CodeAlreadyExists, nil},
		{vault.ErrFoldersUnreadable, CodeFoldersUnreadable, nil},
		{ErrWorkDirUnavailable, CodeWorkDirUnavailable, nil},
		{vault.ErrWorkDirTaken, CodeWorkDirTaken, constantSentence("that version already has a folder with files of its own")},
		{ErrStateViolation, CodeStateViolation, stateViolationSentence},
		{ErrMethodNotFound, CodeMethodNotFound, nil},
		{ErrFetchFailed, CodeFetchFailed, fetchFailedSentence},
		{ErrInvalidNamespace, CodeInvalidNamespace, nil},
		{ErrDependentsExist, CodeDependentsExist, nil},
		{ErrPlatformNotSupported, CodePlatformNotSupported, constantSentence("no target for the current platform")},
		{ErrMissingVariable, CodeMissingVariable, error.Error},
		{ErrReservedVariable, CodeReservedVariable, error.Error},
		{ErrPortTaken, CodePortTaken, portTakenSentence},
		{ErrInvalidConfig, CodeInvalidConfig, error.Error},
		{ErrInvalidManifest, CodeInvalidManifest, nil},
		{ErrChannelNotFound, CodeChannelNotFound, error.Error},
		{deptree.ErrCyclicDependency, CodeCyclicDependency, constantSentence("cyclic dependency")},
		{ErrInvalidPairingCode, CodeInvalidPairingCode, nil},
		{ErrUnauthorized, CodeUnauthorized, nil},
		{ErrNoSurface, CodeNoSurface, nil},
		{ErrNoApp, CodeNoApp, nil},
		{ErrExecutionSuperseded, CodeExecutionSuperseded, constantSentence("internal error")},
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

func fetchFailedSentence(
	err error,
) string {
	if errors.Is(err, resolver.ErrRepositoryTooLarge) {
		return "fetch failed: the repository is too large"
	}
	if errors.Is(err, resolver.ErrManifestTooLarge) {
		return "fetch failed: the manifest is too large"
	}
	return ErrFetchFailed.Error()
}

func stateViolationSentence(
	err error,
) string {
	if violation, ok := errors.AsType[*StateViolationError](err); ok {
		return violation.Error()
	}
	if busy, ok := errors.AsType[*FamilyBusyError](err); ok {
		return busy.Error()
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

func portTakenSentence(
	err error,
) string {
	if taken, ok := errors.AsType[*PortTakenError](err); ok {
		return taken.Error()
	}
	return ErrPortTaken.Error()
}

func arrowInstalledSentence(
	err error,
) string {
	if affected, ok := errors.AsType[*AffectedArrowsError](err); ok {
		return affected.Error()
	}
	return ErrArrowInstalled.Error()
}

func programLeftSentence(
	err error,
) string {
	if left, ok := errors.AsType[*ProgramLeftError](err); ok {
		return left.Error()
	}
	return ErrProgramLeft.Error()
}

func outputNotFoundSentence(
	err error,
) string {
	if lost, ok := errors.AsType[*OutputLostError](err); ok {
		return lost.Error()
	}
	return ErrOutputNotFound.Error()
}

func detailOf(
	err error,
) map[string]any {
	if left, ok := errors.AsType[*ProgramLeftError](err); ok {
		return left.Detail()
	}
	if detailed, ok := errors.AsType[detailedError](err); ok {
		return detailed.Detail()
	}
	return nil
}
