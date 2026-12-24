package shelltext

type frame struct {
	kind       kind
	until      string
	isCommand  bool
	isIndented bool
}
