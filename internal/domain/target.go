package domain

import "slices"

type Target struct {
	Requirements Requirement       `json:"requirements"`
	Tools        []DependencyEdge  `json:"tools"`
	Services     []DependencyEdge  `json:"services"`
	Exports      map[string]string `json:"exports"`
	Lifecycle    TargetLifecycle   `json:"lifecycle"`
	Methods      map[string]Method `json:"methods"`
	MethodOrder  []string          `json:"method_order,omitempty"`
	Expose       Expose            `json:"expose"`
}

func (t Target) Needs(
	ns Namespace,
) bool {
	means := func(edge DependencyEdge) bool { return edge.Means(ns) }
	return slices.ContainsFunc(t.Tools, means) || slices.ContainsFunc(t.Services, means)
}

func (t Target) Meant(
	versions []Arrow,
) (meant []Namespace) {
	for _, edge := range slices.Concat(t.Tools, t.Services) {
		ns, found := edge.Meant(versions)
		if !found || slices.Contains(meant, ns) {
			continue
		}
		meant = append(meant, ns)
	}
	return meant
}
