// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	hostprograms "go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/testutil"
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

	commandLinks := map[string]string{
		exe(afaktName): filepath.Join(here.root, "current", exe(afaktName)),
		exe("afaktup"): filepath.Join(here.root, updaterName, exe("afaktup")),
	}
	if here.inPlace {
		commandLinks = nil // The commands are the current version, which expect checked.
	}

	for name, wantLink := range commandLinks {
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
	binary := testutil.Binary(t, os.Getenv("AFAKTUP_TEST_BINARY"))
	cmd := here.program(binary, "service", "enable", updaterName)

	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "wait for the switch") {
		t.Fatalf("service enable %s: %v, %q; want refusal waiting for the switch",
			updaterName, err, out)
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

	writeFile(filepath.Join(versionDir, exe(afaktName)), "#!/bin/sh\necho v0.1.0\n", 0o755)
	writeFile(filepath.Join(versionDir, exe("afaktup")), "#!/bin/sh\necho v0.1.0\n", 0o755)
	writeFile(filepath.Join(versionDir, "in-use"), "", 0o600)
	writeFile(filepath.Join(root, "staging", "leftover"), "keep", 0o600)
	writeFile(filepath.Join(root, "lock"), "", 0o600)
	writeFile(filepath.Join(root, "state", "last-run.json"), `{"release":"v0.1.0"}`, 0o600)
	writeFile(filepath.Join(root, "state", "releases", "dev.json"), "present-dev", 0o600)
	writeFile(filepath.Join(root, "state", "sigstore", "trusted_root.json"), "present-trust", 0o600)
	writeFile(filepath.Join(launchAgents, "dev.afakt.updater.plist"), "present-plist", 0o644)

	driver := hostprograms.New()
	current, updaterLink := filepath.Join(root, "current"), filepath.Join(root, updaterName)

	err := errors.Join(driver.Point(current, versionDir), driver.Point(updaterLink, versionDir))
	// Windows has the commands in the link to the current version.
	if err == nil && commands != current {
		err = errors.Join(os.MkdirAll(commands, 0o700),
			os.Symlink(filepath.Join(current, afaktName), filepath.Join(commands, afaktName)),
			os.Symlink(filepath.Join(updaterLink, "afaktup"), filepath.Join(commands, "afaktup")))
	}

	if err != nil {
		t.Fatal(err)
	}
}

func snapshotEntry(rootDir *os.Root, root, path string, entry fs.DirEntry) (string, error) {
	info, err := entry.Info()
	if err != nil {
		return "", fmt.Errorf("stat %s: %w", path, err)
	}

	// Go calls a junction irregular.
	if entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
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
