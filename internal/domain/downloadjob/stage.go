package downloadjob

type Stage string

const (
	StageQueued      Stage = "queued"
	StageDownloading Stage = "downloading"
	StageInstalling  Stage = "installing"
	StageDone        Stage = "done"
	StageFailed      Stage = "failed"
	StageCancelled   Stage = "cancelled"
)

func (s Stage) Waiting() bool {
	return s == StageQueued || s == StageDownloading
}

func (s Stage) Finished() bool {
	return s == StageDone || s == StageFailed || s == StageCancelled
}

func (s Stage) Known() bool {
	return s == StageInstalling || s.Waiting() || s.Finished()
}

func (s Stage) CanAdvanceTo(
	next Stage,
) bool {
	switch s {
	case StageQueued:
		return next == StageDownloading || next == StageInstalling
	case StageDownloading:
		return next == StageDownloading || next == StageQueued || next == StageInstalling
	case StageInstalling, StageDone, StageFailed, StageCancelled:
	}
	return false
}
