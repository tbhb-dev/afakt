// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/capture"
)

const (
	consoleName  = "console"
	consoleLimit = 1 << 20
	privateFile  = 0o600
)

// ConsoleFile returns a console for [Driver] that goes to a file in dir, which
// keeps its first 1 MiB. It makes the file at the first output.
func ConsoleFile(dir string) io.Writer {
	to := &consoleFile{path: filepath.Join(dir, consoleName), begun: false}

	return capture.Limit(to, consoleLimit)
}

// consoleFile appends to the file at path. It keeps no handle, so Windows can
// delete the folder once the VM is gone.
type consoleFile struct {
	path  string
	begun bool // The first write replaced what an earlier VM left.
}

func (c *consoleFile) Write(data []byte) (int, error) {
	if !c.begun {
		err := os.WriteFile(c.path, nil, privateFile)
		if err != nil {
			return 0, err //nolint:wrapcheck // It names the path, and capture adds "write".
		}

		c.begun = true
	}

	file, err := os.OpenFile(c.path, os.O_WRONLY|os.O_APPEND, privateFile)
	if err != nil {
		return 0, err //nolint:wrapcheck // It names the path, and capture adds "write".
	}

	written, err := file.Write(data)

	return written, errors.Join(err, file.Close())
}
