package entries

type codedError interface {
	error
	Code() int
}
