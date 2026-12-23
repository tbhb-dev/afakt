// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Compare with the folder that create uses.

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	store "go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
)

// The VM image store reads the folder of the resolved configuration, from the
// function that the workload commands call.
func TestVMImagesFolder(t *testing.T) {
	base, override := t.TempDir(), t.TempDir()
	file := filepath.Join(t.TempDir(), "config.toml")
	configured, settings := filepath.Join(base, "afakt", "workloads"), ""

	switch runtime.GOOS {
	case "linux": // Only Linux accepts storage settings.
		configured = t.TempDir()
		settings = "[storage]\nassets='" + configured + "'"
	case "windows": // It has no default folder.
		configured = ""
	}

	err := os.WriteFile(file, []byte(settings), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("AFAKT_CONFIG", file)
	t.Setenv("XDG_STATE_HOME", base)

	for assets, want := range map[string]string{"": configured, override: override} {
		t.Setenv("AFAKT_VM_ASSETS", assets)

		images, ok := VMImages().Store.(store.Store)
		if !ok {
			t.Fatal("unexpected store")
		}

		got, err := images.Folder()
		if got != want || (err != nil) != (want == "") {
			t.Fatalf("%q, want %q: %v", got, want, err)
		}
	}
}
