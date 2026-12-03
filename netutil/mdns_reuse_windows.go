//go:build windows

package netutil

import "syscall"

func setSocketReuseAddr(network, address string, c syscall.RawConn) error {
	var sockErr error
	if err := c.Control(func(fd uintptr) {
		sockErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	}); err != nil {
		return err
	}
	return sockErr
}

func joinIPv4Multicast(c syscall.RawConn, group, ifaceIP [4]byte) error {
	var sockErr error
	if err := c.Control(func(fd uintptr) {
		mreq := &syscall.IPMreq{
			Multiaddr: group,
			Interface: ifaceIP,
		}
		sockErr = syscall.SetsockoptIPMreq(syscall.Handle(fd), syscall.IPPROTO_IP, syscall.IP_ADD_MEMBERSHIP, mreq)
	}); err != nil {
		return err
	}
	return sockErr
}
