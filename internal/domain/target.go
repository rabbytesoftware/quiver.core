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

func (t Target) Allows(
	ns Namespace,
) bool {
	allows := func(edge DependencyEdge) bool { return edge.Allows(ns) }
	return slices.ContainsFunc(t.Tools, allows) || slices.ContainsFunc(t.Services, allows)
}

func (t Target) StandsFor(
	versions []Arrow,
) (rows []Namespace) {
	for _, edge := range slices.Concat(t.Tools, t.Services) {
		ns, found := edge.StandsFor(versions)
		if !found || slices.Contains(rows, ns) {
			continue
		}
		rows = append(rows, ns)
	}
	return rows
}
