package method

type ConsentDTO struct {
	Required    bool                   `json:"required" yaml:"required"`
	Permissions []ConsentPermissionDTO `json:"permissions" yaml:"permissions"`
}
