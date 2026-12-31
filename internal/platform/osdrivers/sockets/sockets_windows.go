// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const (
	// What ErrKept says that afakt deletes.
	deletable = "in a folder with the access list that it sets"
	// The audit log takes an actor of at most this many characters.
	maxActor = 32
)

func listen(ctx context.Context, path string) (net.Listener, error) {
	err := clearPath(ctx, path, windows.WSAECONNREFUSED, func(refused fs.FileInfo) error {
		return remove(path, refused)
	})
	if err != nil {
		return nil, err
	}

	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, unixNetwork, path)

	return listener, errors.Join(err)
}

// remove deletes the refused socket only where no other program can have put something
// else in its place.
func remove(path string, refused fs.FileInfo) error {
	err := checkFolder(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrKept, err)
	}

	current, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect the socket: %w", err)
	}

	if !unchanged(refused, current) {
		return ErrKept
	}

	return errors.Join(os.Remove(path))
}

func checkFolder(path string) error { return errors.Join(files.CheckPrivate(path)) }

// Only an account on the folder's list can have made the socket.
func checkOwner(path string, _ fs.FileInfo) error {
	err := checkFolder(filepath.Dir(path))
	if errors.Is(err, files.ErrNotPrivate) {
		return fmt.Errorf("%w: %w", os.ErrPermission, err)
	}

	return err
}

// self names the account, not its SID, which is longer than a record's actor can be.
func self() (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("find this account: %w", err)
	}

	account, _, _, err := user.User.Sid.LookupAccount("")
	if err != nil {
		return "", fmt.Errorf("find the name of this account: %w", err)
	}

	name := []rune("user:" + account)

	return string(name[:min(len(name), maxActor)]), nil
}

// Windows doesn't say who is at the other end of a Unix socket, and the folder's access list
// is the whole check: a server reads it back at each start, so only its own user, SYSTEM and
// Administrators can open the socket, and afakt trusts every account of the computer. So a
// connection counts as this user's. Comparing processes would add nothing: a sandboxed
// program runs as the same user, and the list is what keeps it out.
func checkPeer(conn syscall.Conn) error {
	return control(conn, func(uintptr) error { return nil })
}
