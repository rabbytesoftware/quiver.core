package runtime

type Process struct {
	Family
	HasInterface bool `json:"hasInterface,omitempty"`
}
