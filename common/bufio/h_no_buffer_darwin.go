package bufio

import (
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	noBufferQueue   = 256 << 10
	noBufferDrained = 64 << 10
)

// hShrinkQueue bounds what the connection may have waiting in the system. By itself that grows to megabytes for each.
func hShrinkQueue(conn syscall.RawConn) {
	_ = conn.Control(func(fd uintptr) {
		size, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_SNDBUF)
		if err == nil && size > noBufferQueue {
			_ = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_SNDBUF, noBufferQueue)
		}
	})
}

// hQueueDrained reports whether most of what the connection has written is on its way and acknowledged.
func hQueueDrained(conn syscall.RawConn) bool {
	drained := true
	_ = conn.Control(func(fd uintptr) {
		waiting, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_NWRITE)
		drained = err != nil || waiting <= noBufferDrained
	})
	return drained
}
