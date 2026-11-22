//go:build !windows

package bufio

// releaseBuffers gives back the buffers of a read that found nothing. They were kept for the next
// read and so held through the wait for data: up to BatchSize buffers of the increased size on
// every idle connection, which a network extension held to 50 MB cannot afford (hiddify-app
// #2635). The next read takes new ones from the pool.
func (w *vectorisedSyscallReadWaiter) releaseBuffers() {
	for i, buffer := range w.buffers {
		if buffer != nil {
			buffer.Release()
			w.buffers[i] = nil
		}
	}
}
