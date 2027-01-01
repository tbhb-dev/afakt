// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package filestest

import (
	"io/fs"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// HasMode reports true: Windows says who may use a file in its access list, which the
// mode doesn't show.
func HasMode(fs.FileInfo, fs.FileMode) bool { return true }

// HasSparseness reports whether the file is sparse exactly when want says so.
func HasSparseness(info fs.FileInfo, want bool) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)

	return ok && (data.FileAttributes&windows.FILE_ATTRIBUTE_SPARSE_FILE != 0) == want
}

// LetOthersRead gives every account of the computer the right to read path.
func LetOthersRead(tb testing.TB, path string) {
	tb.Helper()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		tb.Fatal(err)
	}

	descriptor, err := windows.SecurityDescriptorFromString(
		"D:P(A;;FR;;;WD)(A;;FA;;;" + user.User.Sid.String() + ")",
	)
	if err != nil {
		tb.Fatal(err)
	}

	list, _, err := descriptor.DACL()
	if err == nil {
		err = windows.SetNamedSecurityInfo(
			path, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
			nil, nil, list, nil,
		)
	}

	if err != nil {
		tb.Fatal(err)
	}
}
