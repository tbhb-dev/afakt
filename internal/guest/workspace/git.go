// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workspace

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const dir = "/work/workspace"

// SSH transports Git pack traffic through the PID 1 socket.
func SSH() error {
	conn, err := new(net.Dialer).DialContext(context.Background(), "unix", "/run/git.sock")
	if err != nil {
		return fmt.Errorf("connect Git: %w", err)
	}
	defer func() { _ = conn.Close() }()

	tag := "F"
	if strings.Contains(os.Args[len(os.Args)-1], "git-receive-pack") {
		tag = "P"
	}

	_, err = io.WriteString(conn, tag)
	if err != nil {
		return fmt.Errorf("select Git service: %w", err)
	}

	go func() { _, _ = io.Copy(conn, os.Stdin) }()

	_, err = io.Copy(os.Stdout, conn)
	if err != nil {
		return fmt.Errorf("read Git response: %w", err)
	}

	return nil
}

func git(args ...string) error {
	cmd := exec.CommandContext( //nolint:gosec // Fixed Git subcommands.
		context.Background(),
		"git",
		args...,
	)
	cmd.Dir = dir

	cmd.Env = append(
		os.Environ(),
		"GIT_SSH=/sbin/afakt-guest-init",
		"GIT_SSH_VARIANT=simple",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=safe.directory",
		"GIT_CONFIG_VALUE_0="+dir,
	)

	data, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git: %.2048s: %w", data, err)
	}

	return nil
}

// Prepare checks out a ref when supplied and sets project ownership.
func Prepare(ref string) error {
	if ref != "" {
		err := git("init")
		if err != nil {
			return err
		}

		err = git("fetch", "--", "ssh://worker/repo", ref)
		if err != nil {
			return err
		}

		err = git("checkout", "--detach", "FETCH_HEAD")
		if err != nil {
			return err
		}
	}

	err := exec.CommandContext(context.Background(), "/bin/busybox", "chown", "-R", "1000:1000", dir, "/work/result").
		Run()
	if err != nil {
		return fmt.Errorf("set ownership: %w", err)
	}

	return nil
}

// Extract pushes an optional checkpoint before enforcing the result cap.
func Extract(ref string, limit int64) ([]byte, error) {
	if ref != "" {
		err := git("add", "-A")
		if err != nil {
			return nil, err
		}

		err = git(
			"-c",
			"user.name=afakt",
			"-c",
			"user.email=guest@example.invalid",
			"commit",
			"--allow-empty",
			"-m",
			"Checkpoint",
		)
		if err != nil {
			return nil, err
		}

		err = git("push", "ssh://worker/repo", "HEAD:refs/heads/"+ref)
		if err != nil {
			return nil, err
		}
	}

	return archive(limit)
}

func archive(limit int64) ([]byte, error) {
	cmd := exec.CommandContext(
		context.Background(),
		"/bin/busybox",
		"tar",
		"-czf",
		"-",
		"-C",
		"/work",
		"result",
	)

	reader, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("archive result: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("archive result: %w", err)
	}

	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	_ = reader.Close()

	wait := cmd.Wait()

	if int64(len(data)) > limit {
		return nil, workload.ErrArchiveTooLarge
	}

	if err != nil {
		return nil, fmt.Errorf("archive result: %w", err)
	}

	if wait != nil {
		return nil, fmt.Errorf("compress result: %w", wait)
	}

	return data, nil
}
