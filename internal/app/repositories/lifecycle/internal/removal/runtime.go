package removal

type Runtime interface {
	States
	Stopper
	Uninstaller
}
