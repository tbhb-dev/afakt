// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package files describes how a host system keeps afakt's files. The package host
// picks the driver of the system that a program is built for.
package files

// FS is what each system's driver offers.
//
//nolint:iface // Sparse files and locks join it next.
type FS interface{ Private }

// Private keeps folders closed to other accounts.
//
//nolint:iface // FS has only this part so far.
type Private interface {
	// MakePrivate makes folder and its missing parents, or closes folder to other
	// accounts if it exists.
	MakePrivate(folder string) error
	// OwnedDir makes folder unless it exists. Its parent must exist. Linux and macOS
	// refuse a link, and a folder that another account owns or that others can open.
	// Windows refuses a link or a file, and closes the folder as MakePrivate does.
	OwnedDir(folder string) error
	// CheckOwnedDir refuses what OwnedDir refuses, and a missing folder. It makes and
	// changes nothing. On Windows, it always returns [errors.ErrUnsupported].
	CheckOwnedDir(folder string) error
}
