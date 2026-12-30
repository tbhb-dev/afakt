// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func ownedDir(folder string) error {
	err := os.Mkdir(folder, 0) // Windows doesn't use the mode.
	if err != nil && !errors.Is(err, os.ErrExist) {
		return wrap("make folder", err)
	}

	info, err := os.Lstat(folder)
	if err != nil {
		return wrap("inspect folder", err)
	}

	if !info.IsDir() {
		return fmt.Errorf("%q isn't a folder: %w", folder, os.ErrPermission)
	}

	return makePrivate(folder)
}

// Nothing here can tell who can open a folder on Windows.
func checkOwnedDir(string) error { return errors.ErrUnsupported }

// This account, SYSTEM and Administrators get full control, as in a profile folder.
// SYSTEM's services start the VMs.
func makePrivate(folder string) error {
	const doing = "make a private folder"

	err := os.MkdirAll(folder, 0) // Windows doesn't use the mode.
	if err != nil {
		return wrap(doing, err)
	}

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return wrap("find this account", err)
	}

	// "P" cuts off what the folder above grants. "OICI" covers what's made inside.
	rights, err := windows.SecurityDescriptorFromString(
		"D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")",
	)
	if err != nil {
		return wrap(doing, err)
	}

	list, _, err := rights.DACL()
	if err != nil {
		return wrap(doing, err)
	}

	return wrap(doing, windows.SetNamedSecurityInfo(
		folder, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, list, nil,
	))
}

func owner(os.FileInfo) (int, bool) { return 0, false }

// A file's mode says nothing on Windows about who can read it.
func openToOthers(os.FileInfo) bool { return false }
