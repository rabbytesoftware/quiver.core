package apierr

type detailedError interface {
	error
	Detail() map[string]any
}
