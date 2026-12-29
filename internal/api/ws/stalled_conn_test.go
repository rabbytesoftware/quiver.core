package ws_test

import (
	"net"
	"time"
)

type stalledConn struct {
	net.Conn
	reach      func()
	on         <-chan struct{}
	isUpgraded bool
}

func (c *stalledConn) Write(
	data []byte,
) (int, error) {
	if !c.isUpgraded {
		c.isUpgraded = true
		return c.Conn.Write(data)
	}
	c.reach()
	<-c.on
	return c.Conn.Write(data)
}

func (*stalledConn) SetWriteDeadline(
	time.Time,
) error {
	return nil
}
