// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	noneLeft   = "0 0 0"
	ttyStart   = `{"name":"main","task_id":"one","tty_size":{"width":91,"height":37}}`
	mainStream = `{"name":"main","disk":"image","user":"run","hold":false,"tty":%t,"stdin":%t,` +
		`"args":["sh"],"working_dir":"/src","security":{"main":{"landlock":"none"},"exec":{"landlock":"none"}}}` //nolint:lll // JSON.
)

// startMain starts process 1 with the task ID "one", and hands its task to use.
func startMain(
	t *testing.T, tty, stdin bool, program, start string, use func(workloads.GuestTask),
) (*Workload, *first) {
	t.Helper()

	subject, daemon := workload(t)
	daemon.program = program

	created := createContainer(t, subject, fmt.Sprintf(mainStream, tty, stdin))
	_, failed := startContainer(t, subject, start)

	if created != worked || failed != worked {
		t.Fatalf("create %s, start %s", created, failed)
	}

	serve(t, subject, "one", use)

	return subject, daemon
}

func writePieces(process workloads.GuestProcess, pieces []string, pauses []int) error {
	for i, piece := range pieces {
		if pauses[i] > 0 {
			time.Sleep(time.Duration(pauses[i]) * time.Millisecond)
		}

		_, err := process.Write([]byte(piece))
		if err != nil {
			return err
		}
	}

	return process.CloseWrite()
}

func TestMainInput(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		alphabet := rapid.RuneFrom([]rune("abcd01\n"))
		pieces := rapid.SliceOfN(rapid.StringOfN(alphabet, 1, 32, 32), 0, 6).Draw(run, "pieces")
		pauses := rapid.SliceOfN(rapid.IntRange(0, 2), len(pieces), len(pieces)).Draw(run, "pauses")
		want, got, wrote := strings.Join(pieces, ""), make(chan string, 1), make(chan error, 1)

		subject, _ := startMain(
			t, false, true, "cat >&2; exit 5", streamed, func(task workloads.GuestTask) {
				go func() { wrote <- writePieces(task.Process, pieces, pauses) }()

				got <- collect(t, task)
			},
		)

		gotText, exit, err := <-got, exited(t, subject), <-wrote
		expected := fmt.Sprintf("0 %s, EOF, true 5", want)

		if err != nil || gotText != expected || value(exit.Code) != 5 {
			run.Fatalf("got %q, write %v, exit %v, want %q", gotText, err, exit.Code, expected)
		}
	})
}

func serveMainTTY(
	t *testing.T,
	task workloads.GuestTask,
	release <-chan struct{},
	out chan<- string,
) {
	t.Helper()

	var (
		all     bytes.Buffer
		resized bool
	)

	for buf := make([]byte, 64); ; {
		_, n, err := task.Output.Read(t.Context(), buf)
		all.Write(buf[:n])

		if err != nil {
			break
		}

		if !resized && bytes.Contains(all.Bytes(), []byte("37 91")) {
			<-release

			resized = true

			_ = task.Process.Resize(t.Context(), 120, 40)
			_, _ = task.Process.Write([]byte("\n"))
			_ = task.Process.CloseWrite() // no-op on a terminal
		}
	}

	out <- strings.ReplaceAll(all.String(), "\r", "")
}

func checkExecs(t *testing.T, subject *Workload, daemon *first) {
	t.Helper()

	done := make(chan struct{})

	for _, wantTTY := range []bool{false, true} {
		commandID := fmt.Sprintf("e-%t", wantTTY)
		params := fmt.Sprintf(`{"id":%q,"command":{"args":["true"]},"tty":%t}`, commandID, wantTTY)
		_, err := execCommand(t, subject, params)

		if err != worked {
			t.Fatalf("exec tty=%t failed: %s", wantTTY, err)
		}

		serve(t, subject, commandID, func(task workloads.GuestTask) {
			_ = collect(t, task)

			done <- struct{}{}
		})
		<-done

		if daemon.described.Terminal != wantTTY ||
			strings.Contains(daemon.described.Args[1], `"terminal"`) {
			t.Errorf(
				"exec tty=%t: %t %s", wantTTY, daemon.described.Terminal, daemon.described.Args,
			)
		}
	}
}

func TestMainTerminal(t *testing.T) {
	t.Parallel()

	out, release := make(chan string, 1), make(chan struct{})
	subject, daemon := startMain(
		t, true, true, `stty size; read -r _; stty size; exit 7`, ttyStart,
		func(task workloads.GuestTask) { serveMainTTY(t, task, release, out) },
	)

	again, repeated := startContainer(t, subject, ttyStart)
	if again || repeated != worked {
		t.Fatalf("repeat: %v %s", again, repeated)
	}

	checkExecs(t, subject, daemon)
	close(release)

	got, exit := <-out, exited(t, subject)
	if !strings.Contains(got, "37 91\n") || !strings.Contains(got, "40 120\n") ||
		value(exit.Code) != 7 {
		t.Fatalf("got %q exit %v", got, exit.Code)
	}
}

func TestMainWithoutInput(t *testing.T) {
	t.Parallel()

	got, wrote := make(chan string, 1), make(chan error, 1)
	subject, _ := startMain(t, false, false, "cat", streamed, func(task workloads.GuestTask) {
		_, err := task.Process.Write([]byte("secret"))

		wrote <- err

		got <- collect(t, task)
	})

	if !errors.Is(<-wrote, errNoInput) || <-got != "0 , EOF, true 0" ||
		value(exited(t, subject).Code) != 0 {
		t.Fatal("process 1 received unexpected input")
	}
}

func TestMainFullInput(t *testing.T) {
	t.Parallel()

	blocked := make(chan error, 1)
	subject, daemon := startMain(
		t, false, true, "exec sleep 60", streamed, func(task workloads.GuestTask) {
			go func() {
				_, err := task.Process.Write(make([]byte, 1<<20))

				blocked <- err
			}()
		},
	)

	limited, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	err := subject.Stop(limited)
	if err != nil {
		t.Fatalf("stop blocked on full input: %v", err)
	}

	daemon.kill()

	err = <-blocked
	if err == nil {
		t.Error("blocked write succeeded after process ended")
	}
}

func failedResize(t *testing.T, linger bool) (*Workload, *first, string) {
	t.Helper()

	subject, daemon := workload(t)
	daemon.created = true
	daemon.resize = func(context.Context, uint32, uint32) error {
		if linger {
			daemon.pid *= -1 // Guest's own pidfd signal misses, so containerd's kill decides.
		}

		return io.ErrNoProgress
	}

	if linger {
		daemon.fails.Store("kill", syscall.EIO)
	}

	_ = createContainer(t, subject, fmt.Sprintf(mainStream, true, true))
	_, failed := startContainer(t, subject, ttyStart)

	return subject, daemon, failed
}

func waitClean(t *testing.T, subject *Workload, daemon *first) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for left(subject, daemon) != noneLeft && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	files, _ := filepath.Glob(subject.Logs + "/*")
	if left(subject, daemon) != noneLeft || len(files) != 0 || daemon.pty.Close() == nil {
		t.Fatalf("left=%s files=%v or open pty", left(subject, daemon), files)
	}
}

func TestMainFailedTerminal(t *testing.T) {
	t.Parallel()

	subject, daemon, failed := failedResize(t, false)
	if !strings.Contains(failed, "resize the terminal") || left(subject, daemon) != noneLeft ||
		subject.main != nil {
		t.Fatalf("failed start: %s left=%s main=%v", failed, left(subject, daemon), subject.main)
	}

	// If kill fails too, errLingers is returned and Delete rejects the Created task.
	subject, daemon, failed = failedResize(t, true)
	if !strings.Contains(failed, errLingers.Error()) || left(subject, daemon) != "1 0 1" {
		t.Fatalf("lingering start: %s left=%s", failed, left(subject, daemon))
	}

	daemon.fails.Delete("kill")

	err := subject.Stop(t.Context())
	if err != nil {
		t.Fatalf("stop retry failed: %v", err)
	}

	waitClean(t, subject, daemon)
}
