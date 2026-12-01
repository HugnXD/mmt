package module1_proxy_plugin

import (
	"io"
	"sync"
)

const streamBufferSize = 32 * 1024

var streamBufferPool = sync.Pool{
	New: func() interface{} {
		buf := make([]byte, streamBufferSize)
		return &buf
	},
}

// copyStream copies without buffering the complete payload in RAM.
// A reusable 32 KiB buffer reduces per-request allocations.
func copyStream(dst io.Writer, src io.Reader) (int64, error) {
	bufPtr := streamBufferPool.Get().(*[]byte)
	defer streamBufferPool.Put(bufPtr)

	return io.CopyBuffer(dst, src, *bufPtr)
}
