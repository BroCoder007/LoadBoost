//go:build !windows

package main

import "net"

// Other platforms use the bound source IP and the host's routing policy.
func pin(d *net.Dialer, index int) {}
