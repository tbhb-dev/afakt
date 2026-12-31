// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import "testing"

// PowerShell reads each word back as it was. Its quoting is checked on every system.
func TestShellWordOnWindows(t *testing.T) {
	t.Parallel()

	for word, want := range map[string]string{
		`C:\a.b\s_1.sock`:    `C:\a.b\s_1.sock`,
		"":                   "''",
		`C:\Program Files\s`: `'C:\Program Files\s'`,
		"it's $HOME;`x`":     "'it''s $HOME;`x`'",
		"a,@b":               "'a,@b'",
		"it\u2019s":          "'it\u2019\u2019s'",
	} {
		if got := shellWord("windows", word); got != want {
			t.Errorf("%q: got %s, want %s", word, got, want)
		}
	}
}

// PowerShell runs a quoted program only after the call operator. A POSIX shell takes the
// quoted word as it is.
func TestShellProgram(t *testing.T) {
	t.Parallel()

	const path = `C:\Program Files\afakt\afakt-next.exe`

	for _, test := range []struct{ system, program, want string }{
		{"windows", path, "& '" + path + "'"},
		{"windows", `C:\afakt\afakt-next.exe`, `C:\afakt\afakt-next.exe`},
		{"linux", "/opt/a folder/afakt-next", "'/opt/a folder/afakt-next'"},
		{"linux", "afakt-next", "afakt-next"},
	} {
		if got := shellProgram(test.system, test.program); got != test.want {
			t.Errorf("%s on %s: got %s, want %s", test.program, test.system, got, test.want)
		}
	}
}
