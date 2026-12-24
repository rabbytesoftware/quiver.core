package assembler

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type AssembleOption func(
	options *assembleOptions,
)

func WithTargetRef(
	ref string,
) AssembleOption {
	return func(o *assembleOptions) { o.targetRef = ref }
}

func WithManifest(
	manifest *domain.Arrow,
) AssembleOption {
	return func(o *assembleOptions) { o.manifest = manifest }
}

func ClaimingNothing() AssembleOption {
	return func(o *assembleOptions) { o.claimsNothing = true }
}
