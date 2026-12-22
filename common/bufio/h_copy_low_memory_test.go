//go:build !windows

package bufio

import (
	"bytes"
	"io"
	"sync"
	"testing"

	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type capRecorder struct {
	mu     sync.Mutex
	maxCap int
	data   bytes.Buffer
}

func (w *capRecorder) Write(p []byte) (int, error) { return w.data.Write(p) }

func (w *capRecorder) WriteBuffer(buffer *buf.Buffer) error {
	w.mu.Lock()
	w.maxCap = max(w.maxCap, buffer.Cap())
	w.data.Write(buffer.Bytes())
	w.mu.Unlock()
	buffer.Release()
	return nil
}

// relayMaxBuffer copies size bytes over TCP through copyWaitWithPool and gives the largest
// buffer it relayed with.
func relayMaxBuffer(t *testing.T, size int) int {
	inputConn, outputConn := TCPPipe(t)
	payload := bytes.Repeat([]byte{'x'}, size)
	go func() {
		inputConn.Write(payload)
		inputConn.Close()
	}()
	readWaiter, created := CreateReadWaiter(outputConn)
	require.True(t, created)
	options := N.ReadWaitOptions{BatchSize: DefaultBatchSize}
	readWaiter.InitializeReadWaiter(options)
	destination := &capRecorder{}
	session := NewCopySession(destination, NewExtendedReader(outputConn), outputConn, CopyOptions{ReadWaitOptions: options, IncreaseBufferAfter: DefaultIncreaseBufferAfter})
	_, _, err := copyWaitWithPool(session, destination, NewExtendedReader(outputConn), readWaiter, options)
	if err != nil && err != io.EOF {
		require.NoError(t, err)
	}
	require.Equal(t, size, destination.data.Len())
	return destination.maxCap
}

// With low memory, a connection that has moved more than IncreaseBufferAfter keeps buffers of the
// default size: the 64 KB ones, a batch of them on a vectorised path, were held per connection by
// a network extension held to 50 MB (hiddify-app #2635).
func TestH_LowMemoryRelayKeepsTheDefaultBuffer(t *testing.T) {
	saved := common.LowMemory
	t.Cleanup(func() { common.LowMemory = saved })
	size := 2 * DefaultIncreaseBufferAfter

	common.LowMemory = true
	require.LessOrEqual(t, relayMaxBuffer(t, size), buf.BufferSize+1024)

	common.LowMemory = false
	require.Greater(t, relayMaxBuffer(t, size), buf.BufferSize+1024, "elsewhere a busy connection reads more at once")
}

// plainReader hides the read waiter of its reader, as a connection without one does (VLESS Vision,
// WebSocket, gRPC).
type plainReader struct{ reader io.Reader }

func (r plainReader) Read(p []byte) (int, error) { return r.reader.Read(p) }

// The same for a source without a read waiter, which is relayed by copyExtendedWithPool.
func TestH_LowMemoryRelayWithoutReadWaiterKeepsTheDefaultBuffer(t *testing.T) {
	saved := common.LowMemory
	t.Cleanup(func() { common.LowMemory = saved })
	relay := func() int {
		size := 2 * DefaultIncreaseBufferAfter
		destination := &capRecorder{}
		_, err := Copy(destination, plainReader{bytes.NewReader(make([]byte, size))})
		require.NoError(t, err)
		require.Equal(t, size, destination.data.Len())
		return destination.maxCap
	}

	common.LowMemory = true
	require.LessOrEqual(t, relay(), buf.BufferSize)

	common.LowMemory = false
	require.Greater(t, relay(), buf.BufferSize, "elsewhere a busy connection reads more at once")
}
