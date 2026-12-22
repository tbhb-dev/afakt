// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise private supervisor state.

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/adapter/control"
)

func TestSupervisorLog(t *testing.T) {
	t.Parallel()

	var handle guest

	handle.dir = t.TempDir()
	handle.logPath = filepath.Join(handle.dir, "supervisor.log")

	for _, message := range []string{"first\n", "second\n"} {
		log, err := handle.openSupervisorLog()
		if err != nil {
			t.Fatal(err)
		}

		_, err = log.WriteString(message)
		closeErr := log.Close()

		if err != nil || closeErr != nil {
			t.Fatal(errors.Join(err, closeErr))
		}
	}

	path := filepath.Join(handle.dir, "supervisor.log")
	//nolint:gosec // The path is inside the test temporary directory.
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "first\nsecond\n" {
		t.Fatalf("supervisor log: %q, %v", data, err)
	}

	info, err := os.Stat(path)
	if err != nil || info == nil || info.Mode().Perm() != privateFile {
		t.Fatalf("log permissions: %v, %v", info, err)
	}
}

func TestSupervisorLogRefusesSymlink(t *testing.T) {
	t.Parallel()

	var handle guest

	handle.dir = t.TempDir()
	handle.logPath = filepath.Join(handle.dir, "supervisor.log")
	target := filepath.Join(t.TempDir(), "target")

	err := os.WriteFile(target, nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Symlink(target, filepath.Join(handle.dir, "supervisor.log"))
	if err != nil {
		t.Fatal(err)
	}

	log, err := handle.openSupervisorLog()
	if log != nil {
		_ = log.Close()
	}

	if !errors.Is(err, unix.ELOOP) {
		t.Fatalf("expected symlink refusal, got %v", err)
	}
}

func TestRestoreControlSocket(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keep the test path short under Bazel.

	var plan boot

	plan.Socket = filepath.Join(t.TempDir(), "afakt", "id", "control")
	plan.Key = make([]byte, control.KeySize)

	stop, err := plan.listen(func(conn net.Conn, op byte) { _, _ = conn.Write([]byte{op}) })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	err = os.RemoveAll(filepath.Dir(plan.Socket))
	if err != nil {
		t.Fatal(err)
	}

	var handle guest

	handle.socket, handle.key = plan.Socket, plan.Key

	ctx, cancel := context.WithTimeout(t.Context(), stopLimit)
	defer cancel()

	conn, err := handle.askStop(ctx, 'K')
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}

	_ = conn.Close()
}

func TestSocketDirectory(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "afakt")
	err := socketDirectory(dir)
	info, statErr := os.Stat(dir)
	if err != nil || statErr != nil || info.Mode().Perm() != privateDir {
		t.Fatal(info, err, statErr)
	}

	link := filepath.Join(t.TempDir(), "link")

	err = os.Symlink(dir, link)
	if err != nil || socketDirectory(link) == nil {
		t.Fatal("expected refusal of a symbolic link", err)
	}

	//nolint:gosec // Check that a directory open to others fails.
	err = os.Chmod(dir, 0o755)
	if err != nil || !errors.Is(socketDirectory(dir), os.ErrPermission) {
		t.Fatal("expected refusal of a shared directory", err)
	}
}
