package bufio

import "net"

// HWaitForBuffers is for Apple's systems, see h_no_buffer.go.
func HWaitForBuffers(conn net.Conn) net.Conn { return conn }
