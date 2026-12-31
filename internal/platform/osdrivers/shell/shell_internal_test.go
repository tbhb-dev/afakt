// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shell

import "testing"

// A POSIX shell reads each word back as it was. Its quoting is checked on every system.
func TestPOSIXWord(t *testing.T) {
	t.Parallel()

	for word, want := range map[string]string{
		"afakt-next":         "afakt-next",
		"/run/a.b/s_1.sock":  "/run/a.b/s_1.sock",
		"":                   "''",
		"/Application Sup/s": "'/Application Sup/s'",
		"it's $HOME;`x`":     "'it'\\''s $HOME;`x`'",
		"~/s":                "'~/s'",
	} {
		if got := posixWord(word); got != want {
			t.Errorf("%q: got %s, want %s", word, got, want)
		}
	}
}

// PowerShell reads each word back as it was. Its quoting is checked on every system.
func TestPowerShellWord(t *testing.T) {
	t.Parallel()

	for word, want := range map[string]string{
		`C:\a.b\s_1.sock`:    `C:\a.b\s_1.sock`,
		"":                   "''",
		`C:\Program Files\s`: `'C:\Program Files\s'`,
		"it's $HOME;`x`":     "'it''s $HOME;`x`'",
		"a,@b":               "'a,@b'",
		"it\u2019s":          "'it\u2019\u2019s'",
	} {
		if got := powerShellWord(word); got != want {
			t.Errorf("%q: got %s, want %s", word, got, want)
		}
	}
}

// PowerShell runs a quoted program only after the call operator.
func TestPowerShellProgram(t *testing.T) {
	t.Parallel()

	const path = `C:\Program Files\afakt\afakt-next.exe`

	for program, want := range map[string]string{
		path:                      "& '" + path + "'",
		`C:\afakt\afakt-next.exe`: `C:\afakt\afakt-next.exe`,
	} {
		if got := powerShellProgram(program); got != want {
			t.Errorf("%s: got %s, want %s", program, got, want)
		}
	}
}
