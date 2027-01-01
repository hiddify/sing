package deadline

import (
	"net"
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing/common/bufio"

	"github.com/stretchr/testify/require"
)

// hStreamPacketConn has no read deadline, as UDP inside a stream.
type hStreamPacketConn struct {
	net.PacketConn
	closed chan struct{}
}

func (c *hStreamPacketConn) ReadFrom([]byte) (int, net.Addr, error) {
	<-c.closed
	return 0, nil, net.ErrClosed
}
func (c *hStreamPacketConn) SetReadDeadline(time.Time) error  { return os.ErrInvalid }
func (c *hStreamPacketConn) NeedAdditionalReadDeadline() bool { return true }

// A deadline set while a read already waits ends it, as quic-go's Transport.Close needs.
func TestH_DeadlineEndsAReadThatWaits(t *testing.T) {
	conn := &hStreamPacketConn{closed: make(chan struct{})}
	defer close(conn.closed)
	wrapped := NewPacketConn(bufio.NewPacketConn(conn))
	done := make(chan error, 1)
	go func() {
		_, _, err := wrapped.ReadFrom(make([]byte, 1500))
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	require.NoError(t, wrapped.SetReadDeadline(time.Now()))
	select {
	case err := <-done:
		require.ErrorIs(t, err, os.ErrDeadlineExceeded)
	case <-time.After(3 * time.Second):
		t.Fatal("the read waits on")
	}
}
