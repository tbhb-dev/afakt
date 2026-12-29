// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/faults"
)

// probeFolder makes a folder for a socket, which t.TempDir is too long for under Bazel.
func probeFolder(t *testing.T) string {
	t.Helper()

	folder, err := os.MkdirTemp("/tmp", "probe") //nolint:usetesting // See above.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	return folder
}

func probeListener(t *testing.T, path string) *net.UnixListener {
	t.Helper()

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}

// readProbe reads from the next connection, and gives both 10 seconds.
func readProbe(listener *net.UnixListener) error {
	limit := time.Now().Add(10 * time.Second)

	err := listener.SetDeadline(limit)
	if err != nil {
		return errors.Join(err)
	}

	conn, err := listener.Accept()
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = conn.Close() }()

	err = conn.SetReadDeadline(limit)
	if err != nil {
		return errors.Join(err)
	}

	_, err = conn.Read(make([]byte, 1))

	return errors.Join(err)
}

func anyPath(string) error { return nil }

// Each row makes something that isn't a private socket with a server. The probe says
// so, and leaves the folder's mode as it is.
func TestProbeRefuses(t *testing.T) {
	t.Parallel()

	for name, setup := range map[string]func(t *testing.T, path string) error{
		"no folder": func(_ *testing.T, path string) error { return os.Remove(filepath.Dir(path)) },
		"no socket": func(*testing.T, string) error { return nil },
		"file":      func(_ *testing.T, path string) error { return os.WriteFile(path, nil, 0o600) },
		"open folder": func(t *testing.T, path string) error {
			t.Helper()
			probeListener(t, path)

			return os.Chmod(filepath.Dir(path), 0o755) //nolint:gosec // It has to be open to others.
		},
		"link": func(t *testing.T, path string) error {
			t.Helper()
			probeListener(t, path+".real")

			return os.Symlink(path+".real", path)
		},
		"no server": func(t *testing.T, path string) error {
			t.Helper()

			listener := probeListener(t, path)
			listener.SetUnlinkOnClose(false)

			return listener.Close()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			folder := probeFolder(t)
			path := filepath.Join(folder, "link.sock")

			err := setup(t, path)
			if err != nil {
				t.Fatal(err)
			}

			before, _ := os.Stat(folder)
			err = Probe{Validate: anyPath}.Check(t.Context(), path)
			after, _ := os.Stat(folder)

			if fault, _ := faults.Of(err); fault != faults.ModelSocketMissing {
				t.Errorf("got %v", err)
			}

			if before != nil && (after == nil || after.Mode() != before.Mode()) {
				t.Errorf("the folder was %v and is %v", before, after)
			}
		})
	}
}

// A command with another folder for the assets finds no socket, although the server
// listens in its own. The advice is to change the command, because a server that
// restarts with another folder has another database.
func TestProbeOtherAssets(t *testing.T) {
	t.Parallel()

	probeListener(t, filepath.Join(probeFolder(t), "link.sock"))

	err := Probe{Validate: anyPath}.Check(t.Context(), filepath.Join(probeFolder(t), "link.sock"))
	advice := "Leave the server running, and run this command with the server's value of " +
		"AFAKT_STORAGE_ASSETS, or without the variable if the server has none."
	fault, _ := faults.Of(err)

	got := fmt.Sprint(err)
	if fault != faults.ModelSocketMissing || !strings.Contains(got, advice) ||
		strings.Contains(got, "Restart") {
		t.Errorf("got %s", got)
	}
}

// The probe hangs up on a server that listens. A dial that fails for another reason
// says nothing about the server.
func TestProbe(t *testing.T) {
	t.Parallel()

	path := filepath.Join(probeFolder(t), "link.sock")
	listener := probeListener(t, path)
	probe := Probe{Validate: anyPath}

	err := probe.Check(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	err = readProbe(listener)
	if !errors.Is(err, io.EOF) {
		t.Errorf("the probe didn't hang up: %v", err)
	}

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	err = probe.Check(ended, path)
	if err != nil {
		t.Errorf("a canceled dial: %v", err)
	}
}

// A path that no server can have is refused before anything looks at it.
func TestProbeValidates(t *testing.T) {
	t.Parallel()

	var asked string

	path := filepath.Join(probeFolder(t), "link.sock")
	probeListener(t, path)

	err := Probe{Validate: func(path string) error {
		asked = path

		return os.ErrInvalid
	}}.Check(t.Context(), path)
	if asked != path || !errors.Is(err, os.ErrInvalid) {
		t.Errorf("asked about %q: %v", asked, err)
	}
}
