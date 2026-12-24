package shelltext

type move struct {
	text    string
	frames  []frame
	waiting []hereDocument
}
