// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerkey_test

import (
	"testing"

	"golang.org/x/sys/windows"
)

// letOthersRead gives every account of the computer the right to read path.
func letOthersRead(t *testing.T, path string) {
	t.Helper()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}

	descriptor, err := windows.SecurityDescriptorFromString(
		"D:P(A;;FR;;;WD)(A;;FA;;;" + user.User.Sid.String() + ")",
	)
	if err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
}
