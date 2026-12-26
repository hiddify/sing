//go:build !windows

package bufio

import (
	"errors"
	"io"
	"net"
	"runtime"
	"syscall"
	"time"
)

// Apple's systems answer a write to a TCP socket with ENOBUFS when the memory for network packets is used up, which
// some fast uploads at once do on an iPhone. It passes in a moment, but Go gives it to the caller as it is, TLS never
// writes again after an error, and the upload was lost. Here the write waits and goes on.
//
// It waits until most of its own queue is gone. When it only tried again, 16 uploads took every buffer as soon as it was
// free, none was left for sending, and all stood still.
const (
	noBufferLeast = time.Millisecond
	noBufferMost  = 50 * time.Millisecond
	noBufferLimit = 10 * time.Second // without a single byte written
)

var hWaitsForBuffers = runtime.GOOS == "darwin" || runtime.GOOS == "ios"

// HWaitForBuffers makes the writes of a TCP connection wait for the memory of the system, where that is needed.
func HWaitForBuffers(conn net.Conn) net.Conn {
	if tcpConn, isTCP := conn.(*net.TCPConn); isTCP && hWaitsForBuffers {
		return &hBufferConn{tcpConn}
	}
	return conn
}

type hBufferConn struct{ *net.TCPConn }

func (c *hBufferConn) Write(p []byte) (n int, err error) {
	err = hRetryNoBuffer(c.TCPConn, func() (bool, error) {
		written, err := c.TCPConn.Write(p[n:])
		n += written
		return written > 0, err
	})
	return n, err
}

// ReadFrom would write to the connection beneath.
func (c *hBufferConn) ReadFrom(reader io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{c}, reader)
}

func (c *hBufferConn) Upstream() any           { return c.TCPConn }
func (c *hBufferConn) ReaderReplaceable() bool { return true }

// WriterReplaceable lets others find the socket; who writes to that uses NewExtendedWriter or a vectorised writer.
func (c *hBufferConn) WriterReplaceable() bool { return true }

// hRetryNoBuffer calls write again, when there is room, as long as it ends with ENOBUFS. A deadline and the end of the
// connection are noticed by the next write.
func hRetryNoBuffer(conn syscall.Conn, write func() (progress bool, err error)) error {
	_, err := write()
	if err == nil || !errors.Is(err, syscall.ENOBUFS) {
		return err
	}
	rawConn, rawErr := conn.SyscallConn()
	if rawErr != nil {
		return err
	}
	hShrinkQueue(rawConn)
	pause, since := noBufferLeast, time.Now()
	for {
		time.Sleep(pause)
		pause = min(2*pause, noBufferMost)
		if !hQueueDrained(rawConn) && time.Since(since) < noBufferLimit {
			continue
		}
		progress, err := write()
		if err == nil || !errors.Is(err, syscall.ENOBUFS) {
			return err
		}
		if progress {
			pause, since = noBufferLeast, time.Now()
		} else if time.Since(since) > noBufferLimit {
			return err
		}
	}
}

type hRawConn struct{ syscall.RawConn }

func (c hRawConn) SyscallConn() (syscall.RawConn, error) { return c.RawConn, nil }
