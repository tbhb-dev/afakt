// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/driver/windows/files"
)

// Three rules are left, for SYSTEM, Administrators and this account, and what's made
// inside inherits them. Both functions make a folder, and a second call changes nothing.
func TestPrivateFolder(t *testing.T) {
	t.Parallel()

	var driver files.FS

	root := t.TempDir()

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

	for call, closes := range []func(string) error{
		driver.MakePrivate, driver.MakePrivate, driver.OwnedDir, driver.OwnedDir,
	} {
		folder := filepath.Join(root, strconv.Itoa(call/2))

		err = closes(folder)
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

func TestOwnedDirRefuses(t *testing.T) {
	t.Parallel()

	var driver files.FS

	root := t.TempDir()
	file, link := filepath.Join(root, "file"), filepath.Join(root, "link")
	refused := map[string]error{
		file:                                os.ErrPermission,
		link:                                os.ErrPermission,
		filepath.Join(root, "no", "parent"): os.ErrNotExist,
	}

	err := os.WriteFile(file, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Symlink(t.TempDir(), link)
	if err != nil {
		t.Logf("this account can't make links: %v", err)
		delete(refused, link)
	}

	for path, want := range refused {
		err = driver.OwnedDir(path)
		if !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", path, err, want)
		}
	}
}

// Nothing here can tell who opens a folder, so the check never says yes.
func TestWindowsOwnedUnsupported(t *testing.T) {
	t.Parallel()

	var driver files.FS

	folder := t.TempDir()

	err := driver.MakePrivate(folder)
	if err != nil {
		t.Fatal(err)
	}

	err = driver.CheckOwnedDir(folder)
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("a private folder: %v", err)
	}
}
