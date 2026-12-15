package agentplane

import "bytes"

type BoundedBuffer struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (b *BoundedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buffer.Len()

	if remaining <= 0 {
		if len(p) > 0 {
			b.truncated = true
		}
		return len(p), nil
	}

	if len(p) > remaining {
		b.buffer.Write(p[:remaining])
		b.truncated = true
		return len(p), nil
	}

	return b.buffer.Write(p)
}

func NewBoundedBuffer(limit int) *BoundedBuffer {
	return &BoundedBuffer{
		limit: limit,
	}
}

func (b *BoundedBuffer) String() string {
	return b.buffer.String()
}

func (b *BoundedBuffer) Truncated() bool {
	return b.truncated
}
