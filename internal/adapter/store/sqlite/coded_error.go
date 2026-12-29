package sqlite

type codedError interface {
	error
	Code() int
}
