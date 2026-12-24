package runtime

type Family struct {
	Group     int       `json:"group,omitempty"`
	First     ProcessID `json:"first,omitzero"`
	Own       []string  `json:"own,omitempty"`
	IsBrowser bool      `json:"isBrowser,omitempty"`
}
