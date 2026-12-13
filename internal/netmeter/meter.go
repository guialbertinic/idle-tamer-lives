// Package netmeter counts the bytes the program downloads.
package netmeter

import (
	"io"
	"sync/atomic"
)

var total atomic.Int64

// Total is every byte counted since the program started.
func Total() int64 { return total.Load() }

// Counter counts the bytes of one live (and adds them to the total).
type Counter struct{ n atomic.Int64 }

func (c *Counter) Add(n int) {
	if c != nil {
		c.n.Add(int64(n))
	}
	total.Add(int64(n))
}

func (c *Counter) Bytes() int64 {
	if c == nil {
		return 0
	}
	return c.n.Load()
}

// Reader wraps a body so every byte read is counted.
func Reader(r io.Reader, c *Counter) io.Reader { return &reader{r, c} }

type reader struct {
	r io.Reader
	c *Counter
}

func (r *reader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.c.Add(n)
	return n, err
}
