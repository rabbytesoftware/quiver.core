package downloadjob

type Verb string

const (
	VerbInstall Verb = "install"
	VerbUpdate  Verb = "update"
	VerbSwitch  Verb = "switch"
)
