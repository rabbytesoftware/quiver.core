package method

type ConsentPermissionDTO struct {
	Type  string   `json:"type" yaml:"type" enums:"internet"`
	Arrow string   `json:"arrow" yaml:"arrow"`
	Ports []string `json:"ports" yaml:"ports"`
}
