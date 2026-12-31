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
