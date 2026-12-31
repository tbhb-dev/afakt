// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package hydrate

import "testing"

// Safety: a command from exec never runs as root, so a root image's workspace
// belongs to user 1000.
func TestOwner(t *testing.T) {
	t.Parallel()

	for _, row := range []struct{ uid, gid, wantUID, wantGID int }{
		{0, 0, 1000, 1000},
		{0, 27, 1000, 1000},
		{1000, 1000, 1000, 1000},
		{501, 20, 501, 20},
		{70, 0, 70, 0},
	} {
		uid, gid := owner(row.uid, row.gid)
		if uid != row.wantUID || gid != row.wantGID {
			t.Errorf("owner(%d, %d) = %d, %d", row.uid, row.gid, uid, gid)
		}
	}
}
