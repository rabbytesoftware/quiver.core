package runtime

type Download struct {
	State    string
	Place    int
	Received int64
	Total    *int64
}

type DownloadChange struct {
	Paused *bool
	Place  *int
}
