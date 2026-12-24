package udpnat

import (
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// An empty datagram is read like any other. It was an EOF, which ended the session: an
// application that sends one (a keepalive, a probe) lost its UDP connection.
func TestH_EmptyDatagramIsNotTheEnd(t *testing.T) {
	handler := make(testConnectionHandler, 1)
	service := New(handler, testPrepare(testPacketWriter{}), time.Minute, false)
	source, destination := M.ParseSocksaddr("192.0.2.1:1"), M.ParseSocksaddr("192.0.2.2:2")
	service.NewPacket([][]byte{{}}, source, destination, nil)
	service.NewPacket([][]byte{[]byte("next")}, source, destination, nil)
	var conn N.PacketConn = <-handler
	defer conn.Close()
	for _, want := range []string{"", "next"} {
		buffer := buf.NewPacket()
		from, err := conn.ReadPacket(buffer)
		require.NoError(t, err)
		require.Equal(t, destination, from)
		require.Equal(t, want, string(buffer.Bytes()))
		buffer.Release()
	}
}
