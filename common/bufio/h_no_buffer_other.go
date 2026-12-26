//go:build !darwin && !windows

package bufio

import "syscall"

func hShrinkQueue(syscall.RawConn) {}

func hQueueDrained(syscall.RawConn) bool { return true }
