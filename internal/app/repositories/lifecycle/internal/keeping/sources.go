package keeping

type Sources struct {
	Marker  Marker
	States  States
	Kinship Kinship
	Needs   Needs
	Library Library
	HasJob  HasJobFn
}
