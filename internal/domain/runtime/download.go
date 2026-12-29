package runtime

type Download struct {
	State    string
	Place    int
	Received int64
	Total    *int64
}
