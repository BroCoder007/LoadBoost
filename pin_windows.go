package main

import (
	"math/bits"
	"net"
	"syscall"
)

// Windows can choose a different default route even with a source address.
// IP_UNICAST_IF takes the interface index in network byte order.
func pin(d *net.Dialer, index int) {
	d.Control = func(network, address string, c syscall.RawConn) error {
		var e error
		err := c.Control(func(fd uintptr) {
			const ipUnicastIf = 31
			e = syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IP, ipUnicastIf, int(bits.ReverseBytes32(uint32(index))))
		})
		if err != nil {
			return err
		}
		return e
	}
}
