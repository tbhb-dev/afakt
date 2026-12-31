// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shortfoldertest

import (
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder"
)

// Data returns a new folder for a server's data, with a short path.
func Data(t *testing.T) string {
	t.Helper()

	const prefix = "af"

	folder, err := os.MkdirTemp(shortfolder.Parent(os.TempDir(), prefix), prefix)
	if err != nil {
		t.Fatal(err)
	}

	// A server takes only a folder with the access list that PrepareDirectory sets, and
	// that sets it only on a folder that it creates.
	err = os.Remove(folder)
	if err == nil {
		err = folders.PrepareDirectory(folder)
	}

	if err != nil {
		t.Fatal(err)
	}

	// The embedded Temporal keeps its database open until its process ends, so Windows
	// can't remove all of the folder of a server that ran in this one.
	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	// A server takes only a folder with its access list, which PrepareDirectory sets
	// only on a folder that it creates.
	err = os.Remove(folder)
	if err == nil {
		err = folders.PrepareDirectory(folder)
	}

	if err != nil {
		t.Fatal(err)
	}

	return folder
}
