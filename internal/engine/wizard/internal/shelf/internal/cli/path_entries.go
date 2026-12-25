package cli

type PathEntries interface {
	Entries() ([]string, error)
}
