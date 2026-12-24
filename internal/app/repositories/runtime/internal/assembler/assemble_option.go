package assembler

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type AssembleOption func(
	options *assembleOptions,
)

func WithTargetRef(
	ref string,
) AssembleOption {
	return func(o *assembleOptions) {
		o.targetRef = ref
	}
}

func WithRecorded(
	run domainRuntime.Execution,
) AssembleOption {
	return func(o *assembleOptions) {
		o.recorded = &run
	}
}
