// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folderstest makes folders for the tests of a socket, and reads and changes who can
// open them, the way of the system that a test runs on.
package folderstest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// ListDecides says whether a folder's access list alone keeps others from a socket in it, as
// on Windows. Elsewhere, the socket's mode and the system's word on who connects do.
const ListDecides = true

// ErrNotPrivate reports a folder whose access list isn't the one of a private folder.
var ErrNotPrivate = files.ErrNotPrivate

// Short returns a new folder that only this user can open, with a path that's short enough
// for a socket in it. The path is absolute, and below this account's own folder for temporary
// files. It isn't below TEMP or a test's folders, where a whole path can be too long.
func Short(tb testing.TB) string {
	tb.Helper()

	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		tb.Fatal(err)
	}

	return private(tb, filepath.Join(local, "Temp"))
}

// ShortAbsolute is Short with a whole path, for a program that takes no other. It's in the
// temporary folder, or in the nearest folder above that which is short enough.
func ShortAbsolute(tb testing.TB) string {
	tb.Helper()

	// A socket's path has 107 bytes, less the new folder's name and the socket's.
	const longest = 80

	parent := os.TempDir()
	for len(parent) > longest && filepath.Dir(parent) != parent {
		parent = filepath.Dir(parent)
	}

	return private(tb, parent)
}

// private returns a new folder in parent that only this user can open.
func private(tb testing.TB, parent string) string {
	tb.Helper()

	folder, err := os.MkdirTemp(parent, "a")
	if err != nil {
		tb.Fatal(err)
	}

	tb.Cleanup(func() {
		err := os.RemoveAll(folder)
		if err != nil {
			tb.Error(err)
		}
	})

	// PrepareDirectory sets the list only on a folder that it creates.
	err = os.Remove(folder)
	if err == nil {
		err = folders.PrepareDirectory(folder)
	}

	if err != nil {
		tb.Fatal(err)
	}

	return folder
}

// Open lets every user read the folder, by its access list. It skips a test on a system
// without such a list to change.
func Open(tb testing.TB, folder string) {
	tb.Helper()

	everyone, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		tb.Fatal(err)
	}

	list, _, err := read(tb, folder).DACL()
	if err != nil {
		tb.Fatal(err)
	}

	wider, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_READ,
		AccessMode:        windows.GRANT_ACCESS,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeValue: windows.TrusteeValueFromSID(everyone),
		},
	}}, list)
	if err != nil {
		tb.Fatal(err)
	}

	err = windows.SetNamedSecurityInfo(folder, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION, nil, nil, wider, nil)
	if err != nil {
		tb.Fatal(err)
	}
}

// Rules returns who can open the folder, as a text that's equal for equal rules.
func Rules(tb testing.TB, folder string) string {
	tb.Helper()

	// Windows adds "AI" to a list that a program has set, which changes no rule.
	return strings.Replace(read(tb, folder).String(), "D:PAI(", "D:P(", 1)
}

// Private returns what Rules returns for a folder that only this user can open.
func Private(tb testing.TB) string {
	tb.Helper()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		tb.Fatal(err)

		return ""
	}

	list, err := windows.SecurityDescriptorFromString(
		"D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")",
	)
	if err != nil {
		tb.Fatal(err)

		return ""
	}

	return list.String()
}

func read(tb testing.TB, folder string) *windows.SECURITY_DESCRIPTOR {
	tb.Helper()

	found, err := windows.GetNamedSecurityInfo(
		folder, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		tb.Fatal(err)
	}

	return found
}
