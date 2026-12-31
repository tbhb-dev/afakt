// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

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

	rights, err := privateList()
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

// ErrNotPrivate reports a folder that doesn't have the access list that MakePrivate sets.
var ErrNotPrivate = errors.New("the folder doesn't have the access list that afakt sets: full " +
	"control for this account, SYSTEM and Administrators alone, and nothing from the folder " +
	"above. afakt sets it only on a folder that it creates, so name one that isn't there yet")

// CheckPrivate fails unless folder is a folder, and not a link to one, whose access list is
// exactly the one that MakePrivate sets. No app package is on that list, so a sandboxed
// program of this account can't open what's inside, and neither can the account of a virtual
// machine. It changes nothing. Only Windows has it.
func CheckPrivate(folder string) error {
	const doing = "read the folder's access list"

	info, err := os.Lstat(folder)
	if err != nil {
		return wrap("inspect folder", err)
	}

	if !info.IsDir() {
		return fmt.Errorf("%s: %w", folder, ErrNotPrivate)
	}

	found, err := windows.GetNamedSecurityInfo(
		folder, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return wrap(doing, err)
	}

	control, _, err := found.Control()
	if err != nil {
		return wrap(doing, err)
	}

	list, err := privateList()
	if err != nil {
		return wrap(doing, err)
	}

	if control&windows.SE_DACL_PROTECTED == 0 || !slices.Equal(rules(found), rules(list)) {
		return fmt.Errorf("%s: %w", folder, ErrNotPrivate)
	}

	return nil
}

// CheckPrivateFile fails unless path is a regular file whose access list lets only
// this account, SYSTEM and Administrators use it, such as a file that was made in a
// folder of MakePrivate. It changes nothing.
func CheckPrivateFile(path string) error {
	const doing = "read the file's access list"

	info, err := os.Lstat(path)

	switch {
	case err != nil:
		return wrap("inspect file", err)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s isn't a regular file: %w", path, os.ErrPermission)
	}

	found, err := windows.GetNamedSecurityInfo(
		path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return wrap(doing, err)
	}

	private, err := privateList()
	if err != nil {
		return wrap(doing, err)
	}

	var allowed []string
	for _, rule := range rules(private) {
		allowed = append(allowed, trustee(rule))
	}

	// A file without a list, which lets everybody in, has no rule to read, so its
	// trustee isn't allowed either.
	for _, rule := range rules(found) {
		if !strings.HasPrefix(rule, "D;") && !slices.Contains(allowed, trustee(rule)) {
			return fmt.Errorf("others can use %s, whose access list has more than this "+
				"account, SYSTEM and Administrators: %w", path, os.ErrPermission)
		}
	}

	return nil
}

// trustee is who an entry of an access list is about, which is its last field.
func trustee(rule string) string { return rule[strings.LastIndex(rule, ";")+1:] }

// privateList is the list of a private folder. "P" cuts off what the folder above grants.
// "OICI" covers what's made inside.
func privateList() (*windows.SECURITY_DESCRIPTOR, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, wrap("find this account", err)
	}

	list, err := windows.SecurityDescriptorFromString(
		"D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")",
	)
	if err != nil {
		return nil, wrap("make the access list", err)
	}

	return list, nil
}

// rules returns the entries of a descriptor's access list as Windows writes them, in a
// fixed order. Both descriptors go through the same writer, so an account that it writes
// as an alias, such as LA, compares equal.
func rules(descriptor *windows.SECURITY_DESCRIPTOR) []string {
	_, entries, _ := strings.Cut(descriptor.String(), "(")
	found := strings.Split(strings.TrimSuffix(entries, ")"), ")(")
	slices.Sort(found)

	return found
}

func owner(os.FileInfo) (int, bool) { return 0, false }
