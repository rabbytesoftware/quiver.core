package runtime

type ProcessID struct {
	PID   int    `json:"pid,omitempty"`
	Birth string `json:"birth,omitempty"`
}

func (p ProcessID) IsIdentified() bool {
	return p.PID > 0 && p.Birth != ""
}
