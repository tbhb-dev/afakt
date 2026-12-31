// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// VendorFolders are where this computer has a vendor's program, in the order of the
// search: where Claude Code's and Codex's installers and WinGet put one for the user,
// and then where WinGet puts one for everyone. Without an absolute home, it's only
// the last.
func VendorFolders(home string) []string {
	var folders []string

	if filepath.IsAbs(home) {
		local := filepath.Join(home, "AppData", "Local")
		folders = []string{
			filepath.Join(home, ".local", "bin"),
			filepath.Join(local, "Programs", "OpenAI", "Codex", "bin"),
			filepath.Join(local, "Microsoft", "WinGet", "Links"),
		}
	}

	all, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err == nil {
		folders = append(folders, filepath.Join(all, "WinGet", "Links"))
	}

	return folders
}

// Real returns path without the links in it, junctions among them.
// [filepath.EvalSymlinks] can't go through a junction, and Codex's installer makes two.
func Real(path string) (string, error) {
	final, err := finalPath(path)
	if err != nil {
		return "", fmt.Errorf("resolve %q: %w", path, err)
	}

	if share, ok := strings.CutPrefix(final, `\\?\UNC\`); ok {
		return `\\` + share, nil
	}

	return strings.TrimPrefix(final, `\\?\`), nil
}

// finalPath asks Windows where an open file is.
func finalPath(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", fmt.Errorf("encode the path: %w", err)
	}

	// No access to the content, so a file that another program holds opens too. Windows
	// follows each link on the way, and the flag lets it open a folder.
	handle, err := windows.CreateFile(name, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", fmt.Errorf("open: %w", err)
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	buffer := make([]uint16, windows.MAX_LONG_PATH)

	length, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], windows.MAX_LONG_PATH, 0)
	if err != nil {
		return "", fmt.Errorf("ask for the final path: %w", err)
	}

	if int(length) >= len(buffer) {
		return "", fmt.Errorf("a path of %d characters: %w", length, os.ErrInvalid)
	}

	return windows.UTF16ToString(buffer[:length]), nil
}

// Direct reports whether the system runs the file at path itself. It runs a .cmd or
// .bat file through cmd.exe, which reads the arguments again.
func Direct(path string) bool { return strings.EqualFold(filepath.Ext(path), ".exe") }

// HomeEnvironment returns the environment of a program that has home as its user's
// folder and tmp for its temporary files, and the folders in home that it expects.
// Every name that leads a program to a user's folder leads into home.
func HomeEnvironment(home, tmp string) ([]string, []string, error) {
	root, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return nil, nil, fmt.Errorf("find Windows: %w", err)
	}

	roaming := filepath.Join(home, "AppData", "Roaming")
	local := filepath.Join(home, "AppData", "Local")
	// Codex asks Windows for the user's folder and not the environment, so only this
	// name moves its own folder.
	codex := filepath.Join(home, ".codex")
	drive := filepath.VolumeName(home)
	system := filepath.Join(root, "System32")
	search := strings.Join([]string{
		system, root, filepath.Join(system, "Wbem"),
		filepath.Join(system, "WindowsPowerShell", "v1.0"),
	}, string(os.PathListSeparator))

	return []string{
		"HOME=" + home, "USERPROFILE=" + home,
		"HOMEDRIVE=" + drive, "HOMEPATH=" + strings.TrimPrefix(home, drive),
		"APPDATA=" + roaming, "LOCALAPPDATA=" + local,
		"TEMP=" + tmp, "TMP=" + tmp,
		"CODEX_HOME=" + codex,
		"SystemRoot=" + root, "PATH=" + search, "LANG=en_US.UTF-8",
	}, []string{roaming, local, codex}, nil
}
