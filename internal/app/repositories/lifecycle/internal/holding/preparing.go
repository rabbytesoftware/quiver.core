package holding

type Preparing interface {
	Prepare() (done func())
}
