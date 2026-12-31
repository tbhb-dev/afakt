// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets

import (
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"syscall"
)

// The socket's mode lets only its owner connect, and a client asks who listens.
func checkFolder(string) error { return nil }

func checkOwner(_ string, found fs.FileInfo) error { return checkOwnedBy(found, os.Geteuid()) }

// checkOwnedBy fails unless the file of found belongs to the user uid.
func checkOwnedBy(found fs.FileInfo, uid int) error {
	stat, ok := found.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != uid {
		return fmt.Errorf("the socket belongs to another user: %w", os.ErrPermission)
	}

	return nil
}

func self() (string, error) { return "uid:" + strconv.Itoa(os.Geteuid()), nil }

func checkPeer(conn syscall.Conn) error { return checkUser(conn, os.Geteuid(), peer) }

// checkUser fails unless the process at the other end of conn runs as the user uid.
// lookup finds the user of the open socket fd.
func checkUser(conn syscall.Conn, uid int, lookup func(fd uintptr) (int, error)) error {
	return control(conn, func(fd uintptr) error {
		found, err := lookup(fd)

		switch {
		case err != nil:
			return err
		case found != uid:
			return fmt.Errorf("user %d is at the other end: %w", found, os.ErrPermission)
		}

		return nil
	})
}
