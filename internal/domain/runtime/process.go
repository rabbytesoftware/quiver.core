package runtime

type Process struct {
	ProcessID
	Group        int  `json:"group,omitempty"`
	HasInterface bool `json:"hasInterface,omitempty"`
}
