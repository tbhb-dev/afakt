// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afstate_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
)

func TestFolder(t *testing.T) {
	t.Parallel()

	home := t.TempDir()

	folder, err := afstate.Folder(func(name string) (string, bool) {
		if name == "HOME" {
			return home, true
		}

		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}

	if !filepath.IsAbs(folder) || filepath.Base(folder) != "af" ||
		!strings.Contains(folder, "afakt") {
		t.Error(folder)
	}

	// Windows asks the system and not the environment.
	_, err = afstate.Folder(func(string) (string, bool) { return "", false })
	if err != nil && !errors.Is(err, os.ErrInvalid) {
		t.Error(err)
	}
}
