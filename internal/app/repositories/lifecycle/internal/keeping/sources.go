package keeping

type Sources struct {
	Marker  Marker
	States  States
	Kinship Kinship
	Library Library
	Rows    Rows
	Table   Table
	HasJob  HasJobFn
}
