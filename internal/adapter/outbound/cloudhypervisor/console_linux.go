// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

const (
	consoleName  = "console"
	consoleLimit = 1 << 20
	tailLimit    = 2048
)

// console keeps the first output of the VM in a file, and the last in memory
// for errors. The guest controls both, so both have a limit.
type console struct {
	mu   sync.Mutex
	file *os.File
	room int
	last []byte
}

func openConsole(path string) (*console, error) {
	const private = 0o600

	//nolint:gosec // The caller's folder for this VM.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|unix.O_NOFOLLOW, private)
	if err != nil {
		return nil, fmt.Errorf("open the console file: %w", err)
	}

	return &console{mu: sync.Mutex{}, file: file, room: consoleLimit, last: nil}, nil
}

// Write never fails: a failure would close the pipe that the VM writes to.
func (c *console) Write(data []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	written, err := c.file.Write(data[:min(len(data), c.room)])
	if err == nil {
		c.room -= written
	}

	c.last = append(c.last, data[max(0, len(data)-tailLimit):]...)
	c.last = c.last[max(0, len(c.last)-tailLimit):]

	return len(data), nil
}

// Close closes the file. The tail stays readable.
func (c *console) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	err := c.file.Close()
	if errors.Is(err, os.ErrClosed) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("close the console file: %w", err)
	}

	return nil
}

func (c *console) tail() string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return strings.TrimSpace(string(c.last))
}
