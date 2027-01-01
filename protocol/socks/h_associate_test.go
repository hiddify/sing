package socks

import (
	"bufio"
	"context"
	"net"
	"testing"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/protocol/socks/socks5"
)

// The address in a UDP ASSOCIATE is where the client sends from, zeros when it does not know (RFC 1928, section 4). For
// a private destination it was the loopback of the other family. Xray-core 26.12 takes packets from that address
// only, and dropped all of them.
func TestH_AssociateNamesNoDestination(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	requests := make(chan socks5.Request, 2)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				reader := bufio.NewReader(conn)
				if _, err := socks5.ReadAuthRequest(reader); err != nil {
					return
				}
				_ = socks5.WriteAuthResponse(conn, socks5.AuthResponse{Method: socks5.AuthTypeNotRequired})
				request, err := socks5.ReadRequest(reader)
				if err != nil {
					return
				}
				requests <- request
				_ = socks5.WriteResponse(conn, socks5.Response{ReplyCode: socks5.ReplyCodeSuccess, Bind: M.SocksaddrFromNet(listener.Addr())})
				_, _ = conn.Read(make([]byte, 1))
			}()
		}
	}()
	client := NewClient(N.SystemDialer, M.SocksaddrFromNet(listener.Addr()), Version5, "", "")
	for _, test := range []struct{ network, destination, want string }{
		{N.NetworkUDP, "192.168.1.1:53", "0.0.0.0:0"},
		{N.NetworkUDP, "[fd00::1]:53", "[::]:0"},
		{N.NetworkUDP, "192.0.2.1:53", "0.0.0.0:0"},
		{N.NetworkTCP, "192.168.1.1:53", "192.168.1.1:53"},
	} {
		conn, err := client.DialContext(context.Background(), test.network, M.ParseSocksaddr(test.destination))
		if err != nil {
			t.Fatal(test, err)
		}
		conn.Close()
		if got := (<-requests).Destination.String(); got != test.want {
			t.Errorf("%s to %s: the request names %s, not %s", test.network, test.destination, got, test.want)
		}
	}
}
