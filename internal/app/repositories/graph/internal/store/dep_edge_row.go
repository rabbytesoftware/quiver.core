package store

type DepEdgeRow struct {
	FromNamespace string `gorm:"primaryKey;column:from_namespace;index:idx_graph_dep_edges_from"`
	FromVersion   string `gorm:"primaryKey;column:from_version;index:idx_graph_dep_edges_from"`
	ToNamespace   string `gorm:"primaryKey;column:to_namespace;index:idx_graph_dep_edges_to"`
	ToVersion     string `gorm:"primaryKey;not null;column:to_version;index:idx_graph_dep_edges_to"`
	Constraint    string `gorm:"not null;column:constraint"`
	DepType       string `gorm:"not null;column:dep_type"`
}

func (DepEdgeRow) TableName() string { return "graph_dep_edges" }
