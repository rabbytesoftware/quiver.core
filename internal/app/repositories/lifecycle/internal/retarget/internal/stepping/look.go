package stepping

type Look interface {
	HoldLook() (release func())
}
