// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

const burst = 8

// ErrFlood reports that the console exceeded its burst allowance.
var ErrFlood = errors.New("guest console rate exceeded")

// Console drops output beyond eight writes per second without blocking PID 1.
type Console struct {
	Destination io.Writer
	mu          sync.Mutex
	start       time.Time
	count       int
}

func (c *Console) Write(data []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if time.Since(c.start) >= time.Second {
		c.start = time.Now()
		c.count = 0
	}

	if c.count >= burst {
		return 0, ErrFlood
	}

	c.count++

	n, err := c.Destination.Write(data)
	if err != nil {
		return n, fmt.Errorf("write console: %w", err)
	}

	return n, nil
}
