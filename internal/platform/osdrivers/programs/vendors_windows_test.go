// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

func TestVendorFolders(t *testing.T) {
	t.Parallel()

	all, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		t.Fatal(err)
	}

	system := []string{filepath.Join(all, "WinGet", "Links")}
	want := append([]string{
		`C:\Users\person\.local\bin`,
		`C:\Users\person\AppData\Local\Programs\OpenAI\Codex\bin`,
		`C:\Users\person\AppData\Local\agy\bin`,
		`C:\Users\person\AppData\Local\Microsoft\WinGet\Links`,
	}, system...)

	if got := programs.VendorFolders(`C:\Users\person`); !slices.Equal(got, want) {
		t.Errorf("folders: %q, want %q", got, want)
	}

	for _, home := range []string{"", "relative", `\no\drive`} {
		if got := programs.VendorFolders(home); !slices.Equal(got, system) {
			t.Errorf("folders of %q: %q, want %q", home, got, system)
		}
	}
}

func TestDirect(t *testing.T) {
	t.Parallel()

	for path, want := range map[string]bool{
		`C:\x\claude.exe`: true, `C:\x\claude.EXE`: true,
		`C:\x\claude.cmd`: false, `C:\x\claude.bat`: false, `C:\x\claude.ps1`: false,
		`C:\x\claude`: false, `C:\x\claude.exe.cmd`: false,
	} {
		if programs.Direct(path) != want {
			t.Errorf("Direct(%q) = %t", path, !want)
		}
	}
}

// A junction needs no right to make, unlike a symbolic link, and installers use them.
func TestRealThroughJunctions(t *testing.T) {
	t.Parallel()

	folder, err := programs.Real(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	release := filepath.Join(folder, "releases", "one")
	current, visible := filepath.Join(folder, "current"), filepath.Join(folder, "visible")

	err = os.MkdirAll(filepath.Join(release, "bin"), 0o700)
	if err == nil {
		err = os.WriteFile(filepath.Join(release, "bin", "codex.exe"), nil, 0o600)
	}

	if err != nil {
		t.Fatal(err)
	}

	junction(t, release, current)
	junction(t, filepath.Join(current, "bin"), visible)

	want := filepath.Join(release, "bin", "codex.exe")

	got, err := programs.Real(filepath.Join(visible, "codex.exe"))
	if err != nil || !strings.EqualFold(got, want) {
		t.Errorf("Real = %q, %v, want %q", got, err, want)
	}

	_, err = programs.Real(filepath.Join(visible, "absent.exe"))
	if err == nil {
		t.Error("Real of nothing has no error")
	}
}

func junction(t *testing.T, target, link string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "cmd")
	cmd.Args = append(cmd.Args, "/c", "mklink", "/J", link, target)

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
}

// Each name that leads a program to a user's folder leads into its own home.
func TestHomeEnvironment(t *testing.T) {
	t.Parallel()

	const home = `D:\data\sign-ins\home-1`

	env, folders, err := programs.HomeEnvironment(home, home+`\tmp`)
	if err != nil {
		t.Fatal(err)
	}

	values := map[string]string{}

	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		values[name] = value
	}

	for name, want := range map[string]string{
		"HOME": home, "USERPROFILE": home, "HOMEDRIVE": "D:", "HOMEPATH": `\data\sign-ins\home-1`,
		"APPDATA": home + `\AppData\Roaming`, "LOCALAPPDATA": home + `\AppData\Local`,
		"TEMP": home + `\tmp`, "TMP": home + `\tmp`, "CODEX_HOME": home + `\.codex`,
	} {
		if values[name] != want {
			t.Errorf("%s = %q, want %q", name, values[name], want)
		}
	}

	want := []string{home + `\AppData\Roaming`, home + `\AppData\Local`, home + `\.codex`}
	if !slices.Equal(folders, want) || values["SystemRoot"] == "" ||
		!strings.HasPrefix(values["PATH"], values["SystemRoot"]) {
		t.Errorf("folders %q, SystemRoot %q, PATH %q",
			folders, values["SystemRoot"], values["PATH"])
	}
}
