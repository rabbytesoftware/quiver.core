package assembler

type AssembleOption func(*assembleOptions)

func WithTargetRef(
	ref string,
) AssembleOption {
	return func(o *assembleOptions) {
		o.targetRef = ref
	}
}
