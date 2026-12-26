//go:build !windows

package bufio

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestHRetryNoBuffer(t *testing.T) {
	noBuffer := &net.OpError{Op: "write", Err: os.NewSyscallError("write", syscall.ENOBUFS)}
	calls := 0
	require.NoError(t, hRetryNoBuffer(hRawConn{}, func() (bool, error) {
		if calls++; calls < 5 {
			return calls == 2, noBuffer
		}
		return true, nil
	}))
	require.Equal(t, 5, calls)
	reset := errors.New("reset")
	require.Equal(t, reset, hRetryNoBuffer(hRawConn{}, func() (bool, error) { return false, reset }))
}

// The connection is still found as a TCP one, a deadline holds, and what is copied arrives whole.
func TestHWaitForBuffers(t *testing.T) {
	previous := hWaitsForBuffers
	defer func() { hWaitsForBuffers = previous }()
	hWaitsForBuffers = true
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	received := make(chan []byte, 1)
	go func() {
		conn, _ := listener.Accept()
		data, _ := io.ReadAll(conn)
		received <- data
	}()
	dialed, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	conn := HWaitForBuffers(dialed)
	require.NotEqual(t, dialed, conn)
	tcpConn, isTCP := N.CastWriter[*net.TCPConn](conn)
	require.True(t, isTCP)
	require.Equal(t, dialed, net.Conn(tcpConn))
	data := bytes.Repeat([]byte("0123456789"), 300000)
	_, err = Copy(conn, bytes.NewReader(data))
	require.NoError(t, err)
	_, err = io.Copy(conn, bytes.NewReader(data))
	require.NoError(t, err)
	require.NoError(t, conn.SetWriteDeadline(time.Now().Add(-time.Second)))
	_, err = conn.Write(data)
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)
	conn.Close()
	require.Equal(t, append(data, data...), <-received)
}
