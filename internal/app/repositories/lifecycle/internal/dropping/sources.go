package dropping

type Sources struct {
	Library   Library
	Rows      Rows
	Runtime   Runtime
	Needs     Needs
	Keeping   Keeping
	Removal   Removal
	Queue     Queue
	Manifests Manifests
}
