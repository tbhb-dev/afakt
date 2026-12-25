// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentrun //nolint:testpackage // The tests exercise the unexported embedded scripts.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestRunDetached(t *testing.T) {
	t.Parallel()

	forShell(t, func(t *testing.T, guest guestScripts) {
		t.Helper()

		for _, launch := range []string{`exec "$@"`, `"$@"; exit $?`} {
			trial := guest.freshRun(t)
			_ = os.Remove(filepath.Join(trial.bin, "claude.release"))
			trial.claude(t, `while [ ! -e "$0.release" ]; do sleep 0.05; done; echo stayed`)

			wrapper := "echo $$; sleep 30 >/dev/null 2>&1 & " + launch
			args := append([]string{trial.shell, "-c", wrapper, "starter", trial.shell},
				trial.startArgs("60")...)
			out, err := trial.command(t, "setsid", args...).CombinedOutput()
			group, _, _ := strings.Cut(string(out), "\n")
			trial.kill(group)

			if err != nil {
				t.Fatalf("start (%s): %v, %q", launch, err, out)
			}

			write(t, filepath.Join(trial.bin, "claude.release"), "", 0o600)
			equal(t, trial.wait(t, 5*time.Second, "ended"), "ended\nstayed\n")
		}
	})
}

func TestRunStops(t *testing.T) {
	t.Parallel()

	forShell(t, func(t *testing.T, guest guestScripts) {
		t.Helper()

		for reason, seconds := range map[string]string{"cancelled": "60", "timed-out": "2"} {
			trial := guest.freshRun(t)
			trial.claude(t, "trap '' TERM\nsleep 60 &\necho $!\nwait")
			trial.start(t, seconds, "")

			_, child, _ := strings.Cut(trial.wait(t, 2*time.Second, "running"), "\n")
			if reason == "cancelled" {
				trial.run(t, stopScript)
			}

			trial.wait(t, 15*time.Second, "ended")
			trial.run(t, stopScript)
			equal(t, trial.run(t, `cat "$1/report"`), "agent 137\nstop "+reason+"\n")

			stat, err := os.ReadFile(filepath.Join("/proc", strings.TrimSpace(child), "stat"))

			_, state, _ := strings.Cut(string(stat), ") ")
			if !os.IsNotExist(err) && !strings.HasPrefix(state, "Z ") {
				t.Fatalf("%s: child still running: %q, %v", reason, stat, err)
			}
		}
	})
}

func TestRunReport(t *testing.T) {
	t.Parallel()

	forShell(t, func(t *testing.T, guest guestScripts) {
		t.Helper()

		guest.claude(t, `echo first; while [ ! -e "$0.release" ]; do sleep 0.05; done; echo last`)
		guest.start(t, "30", "")
		equal(t, guest.wait(t, 5*time.Second, "running"), "running\nfirst\n")

		write(t, filepath.Join(guest.bin, "claude.release"), "", 0o600)
		equal(t, guest.wait(t, 5*time.Second, "ended"), "ended\nfirst\nlast\n")
		equal(t, guest.run(t, `cat "$1/report"`), "agent 0\n")
	})
}

func TestRunSignals(t *testing.T) {
	t.Parallel()

	forShell(t, func(t *testing.T, guest guestScripts) {
		t.Helper()

		guest.claude(t, "exec cat /proc/self/status")
		guest.start(t, "10", "")
		_, rest, _ := strings.Cut(guest.wait(t, 5*time.Second, "ended"), "SigIgn:\t")
		mask, _, _ := strings.Cut(rest, "\n")
		ignored, err := strconv.ParseUint(mask, 16, 64)

		if err != nil || ignored&0x6 != 0 {
			t.Fatalf("agent ignores INT or QUIT: SigIgn=%q", mask)
		}
	})
}

func TestRunBrief(t *testing.T) {
	t.Parallel()

	forShell(t, func(t *testing.T, guest guestScripts) {
		t.Helper()

		guest.claude(t, "exec cat")
		rapid.Check(t, func(draw *rapid.T) {
			piece := rapid.StringMatching("[a-z'\x22$\x60\\n\\r]{8,80}").Draw(draw, "piece")
			brief := strings.Repeat(piece, (48<<10)/len(piece)+1)[:48<<10]
			trial := guest.freshRun(t)
			trial.start(t, "10", brief)

			if got := trial.wait(t, 5*time.Second, "ended"); got != "ended\n"+brief {
				draw.Fatal("agent read a different brief")
			}
		})
	})
}

func TestRunUnaltered(t *testing.T) {
	t.Parallel()

	forShell(t, func(t *testing.T, guest guestScripts) {
		t.Helper()

		// The shell maintains these two variables itself.
		guest.claude(t, "unset OLDPWD SHLVL; exec cat /proc/self/environ")
		direct := commandOutput(t, guest.command(t, filepath.Join(guest.bin, "claude")))
		guest.start(t, "10", "")
		equal(t, guest.wait(t, 5*time.Second, "ended"), "ended\n"+direct)
	})
}

func TestRunOnce(t *testing.T) {
	t.Parallel()

	forShell(t, func(t *testing.T, guest guestScripts) {
		t.Helper()

		guest.claude(t, `echo started; while [ ! -e "$0.release" ]; do sleep 0.05; done; cat`)
		guest.start(t, "30", "first")

		err := guest.command(t, guest.shell, guest.startArgs("30")...).Run()
		if err == nil {
			t.Fatal("a second start succeeded")
		}

		write(t, filepath.Join(guest.bin, "claude.release"), "", 0o600)
		equal(t, guest.wait(t, 5*time.Second, "ended"), "ended\nstarted\nfirst")
	})
}

func TestPoll(t *testing.T) {
	t.Parallel()

	forShell(t, func(t *testing.T, guest guestScripts) {
		t.Helper()

		guest.runDir = t.TempDir()
		rapid.Check(t, func(draw *rapid.T) {
			pieces := rapid.SliceOfN(rapid.StringN(1, 16, 32), 1, 8).Draw(draw, "writes")
			stream := filepath.Join(guest.runDir, "stream.jsonl")

			transcript, offset := "", 0

			for _, piece := range pieces {
				transcript += piece
				write(t, stream, transcript, 0o600)

				limit := rapid.IntRange(0, 64).Draw(draw, "limit")

				end := min(offset+limit, len(transcript))
				if got := guest.poll(t, offset, limit); got != "gone\n"+transcript[offset:end] {
					draw.Fatalf("offset %d, limit %d: got %q", offset, limit, got)
				}

				offset = end
			}

			equal(t, guest.poll(t, offset, len(transcript)), "gone\n"+transcript[offset:])
		})
	})
}

type guestScripts struct{ shell, bin, repo, runDir string }

func forShell(t *testing.T, test func(*testing.T, guestScripts)) {
	t.Helper()

	for _, name := range []string{"dash", "busybox"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			binary, shellErr := exec.LookPath(name)
			_, setsidErr := exec.LookPath("setsid")

			if setsidErr != nil || shellErr != nil {
				t.Skipf("requires %s and setsid", name)
			}

			bin := t.TempDir()

			applets := []string{"sh"}
			if name == "busybox" {
				applets = append(
					applets,
					strings.Fields("setsid sleep tail head cat mv mkdir rm")...,
				)
			}

			for _, applet := range applets {
				err := os.Symlink(binary, filepath.Join(bin, applet))
				if err != nil {
					t.Fatal(err)
				}
			}

			shell := filepath.Join(bin, "sh")
			guest := guestScripts{shell: shell, bin: bin, repo: t.TempDir(), runDir: ""}.freshRun(t)
			guest.run(t, `git init -q --template= &&
git -c user.name=Test -c user.email=test@example.com commit -qm copied --allow-empty`)
			test(t, guest)
		})
	}
}

func (guest guestScripts) freshRun(t *testing.T) guestScripts {
	t.Helper()
	guest.runDir = filepath.Join(t.TempDir(), "run")

	t.Cleanup(func() {
		for _, name := range []string{"step", "pid"} {
			//nolint:gosec // Only the PID files in this test's temporary directory.
			data, err := os.ReadFile(filepath.Join(guest.runDir, name))
			if err == nil && t.Failed() {
				guest.kill(strings.TrimSpace(string(data)))
			}
		}
	})

	return guest
}

func (guest guestScripts) kill(group string) {
	id, err := strconv.ParseInt(group, 10, 32)
	if err == nil && id > 1 {
		script := `kill -KILL "-$1" 2>/dev/null`
		//nolint:gosec // The group has a validated ID and belongs to this test.
		_ = exec.CommandContext(context.Background(), guest.shell, "-c", script, "kill", group).
			Run()
	}
}

func (guest guestScripts) command(t *testing.T, name string, args ...string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)

	//nolint:gosec // Only test fixtures and the selected shell run here.
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = guest.repo
	cmd.Env = []string{
		"PATH=" + guest.bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + guest.bin, "PWD=" + guest.repo, "ANTHROPIC_BASE_URL=https://example.invalid",
	}
	cmd.WaitDelay = time.Second

	return cmd
}

func (guest guestScripts) claude(t *testing.T, body string) {
	t.Helper()
	write(t, filepath.Join(guest.bin, "claude"), "#!"+guest.shell+"\n"+body+"\n", 0o700)
}

func (guest guestScripts) startArgs(seconds string) []string {
	return []string{
		"-c", startScript, "start", guest.runDir, guest.repo, seconds, "example", "", runScript,
	}
}

func (guest guestScripts) start(t *testing.T, seconds, brief string) {
	t.Helper()
	cmd := guest.command(t, guest.shell, guest.startArgs(seconds)...)
	cmd.Stdin = strings.NewReader(brief)
	commandOutput(t, cmd)
}

func (guest guestScripts) run(t *testing.T, script string, args ...string) string {
	t.Helper()

	args = append([]string{"-c", script, "script", guest.runDir}, args...)

	return commandOutput(t, guest.command(t, guest.shell, args...))
}

func (guest guestScripts) poll(t *testing.T, offset, limit int) string {
	t.Helper()

	return guest.run(t, pollScript, strconv.Itoa(offset), strconv.Itoa(limit))
}

func (guest guestScripts) wait(t *testing.T, limit time.Duration, state string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()

	ticks := time.NewTicker(25 * time.Millisecond)
	defer ticks.Stop()

	for {
		// Read past the brief limit so the test can see an extra byte.
		out := guest.poll(t, 0, (48<<10)+1)
		got, part, _ := strings.Cut(out, "\n")

		if got == state && (state == "ended" || part != "") && ctx.Err() == nil {
			return out
		}

		select {
		case <-ctx.Done():
			t.Fatalf("poll never reached %s: %q", state, out)
		case <-ticks.C:
		}
	}
}

func commandOutput(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", cmd.Path, err, out)
	}

	return string(out)
}

func write(t *testing.T, name, contents string, mode os.FileMode) {
	t.Helper()

	err := os.WriteFile(name, []byte(contents), mode)
	if err != nil {
		t.Fatal(err)
	}
}

func equal(t *testing.T, got, want string) {
	t.Helper()

	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
