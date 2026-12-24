package udpnat

import "github.com/sagernet/sing/common/buf"

// copyPacket copies a queued datagram into the reader's buffer. An empty datagram is a valid
// one: read like a stream it was an EOF, which ended the session for one empty datagram.
func copyPacket(buffer *buf.Buffer, packet *buf.Buffer) error {
	_, err := buffer.Write(packet.Bytes())
	return err
}
