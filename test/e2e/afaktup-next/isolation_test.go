// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLeavesPresentInstallation checks that afaktup-next never reads, changes,
// creates, or removes anything belonging to a present afaktup installation.
func TestLeavesPresentInstallation(t *testing.T) {
	t.Parallel()

	here := newWorld(t)
	launchAgents := filepath.Join(here.home, "Library", "LaunchAgents")
	presentFiles := []string{
		here.present.Root,
		here.present.Commands,
		launchAgents,
	}

	seedPresentInstallation(t, here.present.Root, here.present.Commands, launchAgents)
	before := snapshotTrees(t, presentFiles)

	one := here.publish()
	here.run(here.first(), 0, one)
	here.expect(one, one, one)

	for name, wantLink := range map[string]string{
		afaktName: filepath.Join(here.root, "current", afaktName),
		"afaktup": filepath.Join(here.root, updaterName, "afaktup"),
	} {
		target, err := os.Readlink(filepath.Join(here.bin, name))
		if err != nil || target != wantLink {
			t.Errorf("afaktup-next command link %s = %q (%v), want %q", name, target, err, wantLink)
		}
	}

	two := here.publish()
	here.update(0, two)
	here.expect(two, two, one, two)

	// Verify the real binary refuses service enable without touching any service manager.
	// service disable is not run here because on macOS launchd would talk to the account's domain.
	binary := os.Getenv("AFAKTUP_TEST_BINARY")
	if binary != "" {
		cmd := here.program(binary, "service", "enable", updaterName)

		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "wait for the switch") {
			t.Fatalf("service enable %s: %v, %q; want refusal waiting for the switch",
				updaterName, err, out)
		}
	}

	after := snapshotTrees(t, presentFiles)
	if !maps.Equal(before, after) {
		t.Fatalf("present installation changed:\nbefore: %v\nafter:  %v", before, after)
	}
}

func seedPresentInstallation(t *testing.T, root, commands, launchAgents string) {
	t.Helper()

	versionDir := filepath.Join(root, "versions", "v0.1.0")
	writeFile := func(path, content string, mode os.FileMode) {
		t.Helper()

		err := os.MkdirAll(filepath.Dir(path), 0o700)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(path, []byte(content), mode)
		if err != nil {
			t.Fatal(err)
		}
	}

	writeFile(filepath.Join(versionDir, afaktName), "#!/bin/sh\necho v0.1.0\n", 0o755)
	writeFile(filepath.Join(versionDir, "afaktup"), "#!/bin/sh\necho v0.1.0\n", 0o755)
	writeFile(filepath.Join(versionDir, "in-use"), "", 0o600)
	writeFile(filepath.Join(root, "staging", "leftover"), "keep", 0o600)
	writeFile(filepath.Join(root, "lock"), "", 0o600)
	writeFile(filepath.Join(root, "state", "last-run.json"), `{"release":"v0.1.0"}`, 0o600)
	writeFile(filepath.Join(root, "state", "releases", "dev.json"), "present-dev", 0o600)
	writeFile(filepath.Join(root, "state", "sigstore", "trusted_root.json"), "present-trust", 0o600)
	writeFile(filepath.Join(launchAgents, "dev.afakt.updater.plist"), "present-plist", 0o644)

	err := os.MkdirAll(commands, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	for link, target := range map[string]string{
		filepath.Join(root, "current"):     versionDir,
		filepath.Join(root, updaterName):   versionDir,
		filepath.Join(commands, afaktName): filepath.Join(root, "current", afaktName),
		filepath.Join(commands, "afaktup"): filepath.Join(root, updaterName, "afaktup"),
	} {
		err = os.Symlink(target, link)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func snapshotEntry(rootDir *os.Root, root, path string, entry fs.DirEntry) (string, error) {
	info, err := entry.Info()
	if err != nil {
		return "", fmt.Errorf("stat %s: %w", path, err)
	}

	if entry.Type()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return "", fmt.Errorf("readlink %s: %w", path, err)
		}

		return fmt.Sprintf("L %s -> %s", info.Mode(), target), nil
	}

	if entry.IsDir() {
		return fmt.Sprintf("D %s", info.Mode()), nil
	}

	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", fmt.Errorf("relative path %s: %w", path, err)
	}

	data, err := rootDir.ReadFile(rel)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}

	return fmt.Sprintf("F %s %q", info.Mode(), data), nil
}

func snapshotTrees(t *testing.T, roots []string) map[string]string {
	t.Helper()

	out := make(map[string]string)

	for _, root := range roots {
		rootDir, err := os.OpenRoot(root)
		if err != nil {
			t.Fatal(err)
		}

		walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			snap, snapErr := snapshotEntry(rootDir, root, path, entry)
			if snapErr != nil {
				return snapErr
			}

			out[path] = snap

			return nil
		})
		closeErr := rootDir.Close()

		if walkErr != nil {
			t.Fatal(walkErr)
		}

		if closeErr != nil {
			t.Fatal(closeErr)
		}
	}

	return out
}
