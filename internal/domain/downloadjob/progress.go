package downloadjob

type Progress struct {
	Files      int
	Received   int64
	Total      *int64
	Rate       int64
	ETASeconds *int64
}
