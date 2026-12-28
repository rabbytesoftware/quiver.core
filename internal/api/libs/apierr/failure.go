package apierr

type Failure struct {
	Status  int
	Code    string
	Message string
	Detail  map[string]any
}
