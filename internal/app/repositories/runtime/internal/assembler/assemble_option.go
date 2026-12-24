package assembler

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
