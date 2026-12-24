package socks

import (
	"context"
	"net"
	"sync/atomic"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/protocol/socks/socks5"
)

// Dials have no deadline of their own, so a server that accepted the connection and stayed silent
// held the caller for ever. Variables for the tests.
var (
	// hHandshakeTimeout bounds the wait for the first answer, which a SOCKS5 server gives at once.
	hHandshakeTimeout = 15 * time.Second
	// hRequestTimeout bounds the whole exchange. The server answers the request once it has reached
	// the destination: Tor takes up to two minutes to build a circuit to an onion site.
	hRequestTimeout = 130 * time.Second
)

// hGreetedConn stops the timer when the server says something.
type hGreetedConn struct {
	net.Conn
	timer *time.Timer
}

func (c *hGreetedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.timer.Stop()
	}
	return n, err
}

// hClientHandshake5 is ClientHandshake5 that closes conn when the server is silent from the start.
func hClientHandshake5(conn net.Conn, command byte, destination M.Socksaddr, username string, password string) (socks5.Response, error) {
	var silent atomic.Bool
	timer := time.AfterFunc(hHandshakeTimeout, func() {
		silent.Store(true)
		conn.Close()
	})
	defer timer.Stop()
	response, err := ClientHandshake5(&hGreetedConn{conn, timer}, command, destination, username, password)
	if err != nil && silent.Load() {
		err = context.DeadlineExceeded
	}
	return response, err
}
