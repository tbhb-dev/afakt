// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/driver/windows/files"
)

// A second call changes nothing.
func TestMakePrivate(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "state")

	for range 2 {
		err := files.FS{}.MakePrivate(folder)
		if err != nil {
			t.Fatal(err)
		}

		checkPrivate(t, folder)
	}
}

func TestOwnedDir(t *testing.T) {
	t.Parallel()

	var driver files.FS

	root := t.TempDir()
	open, file := filepath.Join(root, "open"), filepath.Join(root, "file")

	err := errors.Join(os.Mkdir(open, 0o700), os.WriteFile(file, nil, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	for _, folder := range []string{filepath.Join(root, "new"), open} {
		err = driver.OwnedDir(folder)
		if err != nil {
			t.Fatal(err)
		}

		checkPrivate(t, folder)
	}

	inFile, orphan := driver.OwnedDir(file), driver.OwnedDir(filepath.Join(root, "no", "parent"))
	if !errors.Is(inFile, os.ErrPermission) || !errors.Is(orphan, os.ErrNotExist) {
		t.Error("expected refusal of a file and of a missing parent", inFile, orphan)
	}

	if !errors.Is(driver.CheckOwnedDir(open), errors.ErrUnsupported) {
		t.Error("expected no answer about who can open a folder")
	}
}

func TestOwnedDirRefusesALink(t *testing.T) {
	t.Parallel()

	link := filepath.Join(t.TempDir(), "link")

	err := os.Symlink(t.TempDir(), link)
	if err != nil {
		t.Skipf("this account can't make links: %v", err)
	}

	err = files.FS{}.OwnedDir(link)
	if !errors.Is(err, os.ErrPermission) {
		t.Errorf("expected refusal of a link, got %v", err)
	}
}

// checkPrivate expects three rules, for SYSTEM, Administrators and this account, that
// what's made inside inherits.
func checkPrivate(t *testing.T, folder string) {
	t.Helper()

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
