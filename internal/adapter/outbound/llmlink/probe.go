// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/faults"
)

var (
	errNoServer = errors.New(
		"the server's socket for model requests is missing, or not private to you. " +
			"Leave the server running, and run this command with the server's value of " +
			"AFAKT_STORAGE_ASSETS, or without the variable if the server has none. " +
			"If that doesn't help, the server's log has the reason",
	)

	_ error = syscall.Errno(0)
)

// Probe looks for the server's socket before a workload boots that needs it. The
// supervisor could only log that it isn't there.
type Probe struct {
	// Validate refuses a path that no server can have.
	Validate func(path string) error
}

// Check refuses a socket that no server listens on, or that isn't private to this
// user. It changes nothing. Any other failed dial is no error, because a server that
// answers late may only be busy.
//
//nolint:forbidigo // A probe with a limit of 1 second, for a running server.
func (p Probe) Check(ctx context.Context, path string) error {
	err := p.Validate(path)
	if err != nil {
		return errors.Join(err)
	}

	if private(path, os.Geteuid()) != nil {
		return faults.Wrap(faults.ModelSocketMissing, "", errNoServer)
	}

	dialer := net.Dialer{Timeout: time.Second} //nolint:exhaustruct_v5 // Defaults fit a probe.

	conn, err := dialer.DialContext(ctx, "unix", path)
	if err == nil {
		_ = conn.Close()

		return nil
	}

	if errors.Is(err, syscall.ECONNREFUSED) {
		return faults.Wrap(faults.ModelSocketMissing, "", errNoServer)
	}

	return nil
}

// private refuses a path that isn't a socket of the user with this ID, in a folder
// that only the current user can open.
func private(path string, uid int) error {
	err := files.CheckOwnedDir(filepath.Dir(path))

	switch {
	case errors.Is(err, os.ErrNotExist):
		return errNoSocket
	case err != nil:
		return errFolder
	}

	owner, err := files.SocketOwner(path)

	switch {
	case errors.Is(err, os.ErrNotExist):
		return errNoSocket
	case err != nil || owner != uid:
		return errSocket
	}

	return nil
}
