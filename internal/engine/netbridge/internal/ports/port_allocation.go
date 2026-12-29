package ports

import "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"

type PortAllocation struct {
	Port     int `gorm:"primaryKey"`
	Protocol netbridge.Protocol
	OwnerKey string
	Name     string
	Open     bool
}

func (PortAllocation) TableName() string { return "port_allocations" }
