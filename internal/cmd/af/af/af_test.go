// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"context"
	"embed"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/cmd/af/af"
)

//go:embed testdata/assemble
var assembleFixture embed.FS

func TestAssemble(t *testing.T) {
	t.Chdir(t.TempDir())

	err := os.CopyFS(".", assembleFixture)
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir("testdata/assemble")

	for _, git := range []*exec.Cmd{
		exec.CommandContext(t.Context(), "git", "init", "-q", "--template="),
		exec.CommandContext(t.Context(), "git", "add", "."),
		exec.CommandContext(t.Context(), "git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
			"-c", "commit.gpgsign=false", "commit", "-qm", "fixture"),
	} {
		out, err := git.CombinedOutput()
		if err != nil {
			t.Fatalf("git: %v: %s", err, out)
		}
	}

	var out strings.Builder

	args := []string{"kb", "assemble", "--plain", "--file", "code/new.go"}

	code := af.Main(t.Context(), args, &out, &out, "test")
	if code != 0 || !strings.Contains(out.String(), "K1 Changes (Rules, draft, ") {
		t.Errorf("exit %d, output %q", code, &out)
	}
}

// measure is a command that runs Git.
func measure() []string { return []string{"pr", "size", "HEAD", "HEAD"} }

func TestInterrupted(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	const interrupted = 2

	for name, test := range map[string]struct {
		args []string
		want int
	}{
		"cancelled command":  {measure(), interrupted},
		"with another error": {[]string{"pr", "size"}, interrupted},
		"successful command": {[]string{"version"}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr strings.Builder

			code := af.Main(ctx, test.args, &stdout, &stderr, "test")
			if code != test.want {
				t.Errorf("exit %d, want %d (stdout %q, stderr %q)",
					code, test.want, &stdout, &stderr)
			}
		})
	}
}

func TestGitEndsFirst(t *testing.T) {
	dir := t.TempDir()
	ran := filepath.Join(dir, "ran")
	git := "#!/bin/sh\n: >'" + ran + "'\nkill -KILL $$\n"

	//nolint:gosec // The fake Git has to be executable.
	err := os.WriteFile(filepath.Join(dir, "git"), []byte(git), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", dir)

	_, err = exec.LookPath("git")
	if err != nil {
		t.Skipf("needs a host that runs a shell script as Git: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go func() {
		for ctx.Err() == nil {
			_, statErr := os.Stat(ran)
			if statErr == nil {
				break
			}

			time.Sleep(time.Millisecond)
		}

		// The signal reaches af after Git has ended.
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	var stdout, stderr strings.Builder

	code := af.Main(ctx, measure(), &stdout, &stderr, "test")
	if code != 2 {
		t.Errorf("exit %d, want 2 (stdout %q, stderr %q)", code, &stdout, &stderr)
	}
}
