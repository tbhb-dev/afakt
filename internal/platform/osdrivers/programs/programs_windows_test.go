// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	host "go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs/programstest"
)

func TestFolders(t *testing.T) {
	const variable = "LOCALAPPDATA"

	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(local, "Programs", "afakt")
	want := programs.Folders{Root: root, Commands: filepath.Join(root, "bin")}

	// Neither the process's environment nor the one that the driver gets counts.
	misleading := t.TempDir()
	t.Setenv(variable, misleading)

	programstest.Folders(t, host.Driver{}, map[string]string{variable: misleading}, want, nil)
	programstest.Folders(t, host.Driver{}, nil, want, nil)
}

func TestNames(t *testing.T) {
	t.Parallel()

	var driver host.Driver

	platform, file := driver.Platform(), driver.Executable("afakt")
	if platform != "windows_"+runtime.GOARCH || file != "afakt.exe" {
		t.Errorf("got the platform %q and the file %q", platform, file)
	}

	err := driver.CheckWorkloads()
	if err == nil || err.Error() != "local workloads require macOS or Linux" {
		t.Errorf("got the error %v for local workloads", err)
	}
}

func TestLinks(t *testing.T) {
	t.Parallel()

	var driver host.Driver

	folder := t.TempDir()

	err := driver.Point(filepath.Join(folder, "current"), "versions/1")
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("got the error %v, want %v", err, errors.ErrUnsupported)
	}

	left, err := os.ReadDir(folder)
	if err != nil || len(left) != 0 {
		t.Errorf("Point left %v: %v", left, err)
	}

	err = driver.Sync(folder)
	if err != nil {
		t.Errorf("sync: %v", err)
	}
}
