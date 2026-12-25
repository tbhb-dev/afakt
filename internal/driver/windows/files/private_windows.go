// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package files keeps afakt's files on Windows.
package files

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// FS is the files driver for Windows.
type FS struct{}

// OwnedDir makes folder unless it exists, refuses a link or a file in its place,
// and closes it as [FS.MakePrivate] does. Its parent must exist.
func (f FS) OwnedDir(folder string) error {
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

	return f.MakePrivate(folder)
}

// CheckOwnedDir fails, because this package can't tell who can open a folder on Windows.
func (FS) CheckOwnedDir(string) error { return errors.ErrUnsupported }

// MakePrivate makes folder, or closes it to other accounts if it exists. This
// account, SYSTEM and Administrators get full control, as in a profile folder.
// SYSTEM's services start the VMs.
func (FS) MakePrivate(folder string) error {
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

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}
