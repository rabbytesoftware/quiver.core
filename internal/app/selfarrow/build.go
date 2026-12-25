package selfarrow

type Build struct {
	Version string
	Commit  string
	Channel string
}

func (b Build) isStamped() bool {
	return b.Version != "" && b.Version != unstampedVersion
}
