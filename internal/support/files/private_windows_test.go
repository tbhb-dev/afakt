// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/support/files"
)

// Three rules are left, for SYSTEM, Administrators and this account, and what's made
// inside inherits them. A second call changes nothing.
func TestMakePrivate(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "state")

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	// Windows writes some accounts as an alias, such as LA for the built-in
	// administrator, so take this account's name from a rule of its own.
	own, err := windows.SecurityDescriptorFromString("D:(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}

	rule := own.String()
	account := rule[strings.LastIndex(rule, ";;;"):]
	want := []string{"(A;OICI;FA;;;SY)", "(A;OICI;FA;;;BA)", "(A;OICI;FA" + account}

	for range 2 {
		err = files.MakePrivate(folder)
		if err != nil {
			t.Fatal(err)
		}

		rights, err := windows.GetNamedSecurityInfo(
			folder, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION,
		)
		if err != nil {
			t.Fatal(err)
		}

		got := rights.String()
		if strings.Count(got, "(A;") != len(want) || !strings.HasPrefix(got, "D:P") {
			t.Errorf("the folder's rules are %s", got)
		}

		for _, rule := range want {
			if !strings.Contains(got, rule) {
				t.Errorf("the folder's rules are %s, without %s", got, rule)
			}
		}
	}
}
