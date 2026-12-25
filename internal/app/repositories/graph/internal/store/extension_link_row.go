package store

type ExtensionLinkRow struct {
	Extension string `gorm:"primaryKey;column:extension"`
	Parent    string `gorm:"not null;column:parent;index:idx_graph_extension_links_parent"`
}

func (ExtensionLinkRow) TableName() string {
	return "graph_extension_links"
}
