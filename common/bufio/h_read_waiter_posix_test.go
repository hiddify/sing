//go:build !windows

package bufio

import (
	"syscall"
	"testing"

	"github.com/sagernet/sing/common/buf"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// A vectorised read that finds no data gives its buffers back: it kept them through the wait,
// BatchSize buffers of up to 64 KB on every idle connection (hiddify-app #2635). The read after it
// takes new ones and gets the data.
func TestH_VectorisedReadWaiterHoldsNoBufferWhileIdle(t *testing.T) {
	t.Parallel()
	inputConn, outputConn := TCPPipe(t)
	readWaiter, created := createVectorisedSyscallReadWaiter(outputConn)
	require.True(t, created)
	readWaiter.InitializeReadWaiter(N.ReadWaitOptions{BatchSize: DefaultBatchSize, IncreaseBuffer: true})
	rawConn, err := outputConn.(syscall.Conn).SyscallConn()
	require.NoError(t, err)
	read := func() (done bool) {
		require.NoError(t, rawConn.Control(func(fd uintptr) { done = readWaiter.readFunc(fd) }))
		return
	}

	require.False(t, read(), "no data yet")
	for i, buffer := range readWaiter.buffers {
		require.Nil(t, buffer, "buffer %d is held through the wait", i)
	}

	_, err = inputConn.Write([]byte("hello"))
	require.NoError(t, err)
	require.Eventually(t, read, 2e9, 1e6, "the data arrives")
	require.NoError(t, readWaiter.readErr)
	require.Equal(t, 1, readWaiter.readBuffers)
	require.Equal(t, "hello", string(readWaiter.buffers[0].Bytes()))
	buf.ReleaseMulti(readWaiter.buffers[:1])
}
