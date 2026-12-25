package bracket

type Look interface {
	HoldLook() (release func())
}
