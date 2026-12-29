package errors

const (
	CodeNotFound             = "not_found"
	CodeAlreadyExists        = "already_exists"
	CodeStateViolation       = "state_violation"
	CodeMethodNotFound       = "method_not_found"
	CodeFetchFailed          = "fetch_failed"
	CodeInvalidNamespace     = "invalid_namespace"
	CodeDependentsExist      = "dependents_exist"
	CodePlatformNotSupported = "platform_not_supported"
	CodeMissingVariable      = "missing_variable"
	CodeReservedVariable     = "reserved_variable"
	CodeInvalidConfig        = "invalid_config"
	CodeInvalidManifest      = "invalid_manifest"
	CodeChannelNotFound      = "channel_not_found"
	CodeCyclicDependency     = "cyclic_dependency"
	CodeInvalidPairingCode   = "invalid_pairing_code"
	CodeUnauthorized         = "unauthorized"
	CodeNoSurface            = "no_surface"
	CodeExecutionSuperseded  = "execution_superseded"
	CodeStateUnreadable      = "state_unreadable"
	CodeFolderInUse          = "folder_in_use"
	CodeInternal             = "internal"

	CodeExtensionNotAccepted   = "extension_not_accepted"
	CodeExtensionRemovalFailed = "extension_removal_failed"
	CodeExtensionParentMissing = "extension_parent_missing"
)
