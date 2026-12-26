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
	err = hRetryNoBuffer(func() (bool, error) {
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

// hRetryNoBuffer calls write again, after a pause, as long as it ends with ENOBUFS. A deadline and the end of the
// connection are noticed by the next write.
func hRetryNoBuffer(write func() (progress bool, err error)) error {
	pause, since := noBufferLeast, time.Time{}
	for {
		progress, err := write()
		if err == nil || !errors.Is(err, syscall.ENOBUFS) {
			return err
		}
		now := time.Now()
		if progress || since.IsZero() {
			pause, since = noBufferLeast, now
		} else if now.Sub(since) > noBufferLimit {
			return err
		}
		time.Sleep(pause)
		pause = min(2*pause, noBufferMost)
	}
}
