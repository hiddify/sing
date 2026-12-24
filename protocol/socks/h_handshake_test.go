package socks

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type hSystemDialer struct{ net.Dialer }

func (d *hSystemDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return d.Dialer.DialContext(ctx, network, destination.String())
}

func (d *hSystemDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("unused")
}

// A server that accepts and never answers does not hold the dial.
func TestH_SilentServerEndsDial(t *testing.T) {
	old := hHandshakeTimeout
	hHandshakeTimeout = 200 * time.Millisecond
	defer func() { hHandshakeTimeout = old }()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	closed := make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		io.Copy(io.Discard, conn)
		conn.Close()
		close(closed)
	}()
	client := NewClient(&hSystemDialer{}, M.SocksaddrFromNet(listener.Addr()), Version5, "", "")
	done := make(chan error, 1)
	go func() {
		_, err := client.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("198.51.100.42:443"))
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v, want a timeout", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the dial still waits for a silent server")
	}
	<-closed
}

// A server that answers the greeting may take its time to reach the destination, as Tor does.
func TestH_SlowDestinationIsWaitedFor(t *testing.T) {
	old := hHandshakeTimeout
	hHandshakeTimeout = 200 * time.Millisecond
	defer func() { hHandshakeTimeout = old }()
	for _, version := range []Version{Version4, Version5} {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			request := make([]byte, 64)
			if version == Version5 {
				io.ReadFull(conn, request[:3])
				conn.Write([]byte{5, 0})
			}
			conn.Read(request)
			time.Sleep(600 * time.Millisecond)
			if version == Version5 {
				conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
			} else {
				conn.Write([]byte{0, 90, 0, 0, 0, 0, 0, 0})
			}
		}()
		client := NewClient(&hSystemDialer{}, M.SocksaddrFromNet(listener.Addr()), version, "", "")
		conn, err := client.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("198.51.100.42:443"))
		if err != nil {
			t.Fatalf("version %v: %v", version, err)
		}
		conn.Close()
	}
}
