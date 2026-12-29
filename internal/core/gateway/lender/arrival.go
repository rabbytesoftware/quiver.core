package lender

import "net"

type arrival struct {
	conn net.Conn
	err  error
}
