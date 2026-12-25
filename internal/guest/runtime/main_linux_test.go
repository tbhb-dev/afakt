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

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

const (
	noneLeft   = "0 0 0"
	ttyStart   = `{"name":"main","task_id":"one","tty_size":{"width":91,"height":37},"tunnel":{"id":"out","input_id":"in"}}` //nolint:lll // JSON.
	mainStream = `{"name":"main","disk":"image","user":"run","hold":false,"tty":%t,"stdin":%t,` +
		`"args":["sh"],"working_dir":"/src","security":{"main":{"landlock":"none"},"exec":{"landlock":"none"}}}` //nolint:lll // JSON.
)

func startMain(
	t *testing.T, tty, stdin bool, program, start string, serve func(string, *hostconn.Task),
) (*Workload, *first, <-chan guestv1.ContainerExitedParams) {
	t.Helper()

	subject, daemon, ended := workload(t)
	subject.Logs, daemon.program = t.TempDir(), program
	subject.Serve = func(id string, _ guestv1.ExecTunnel, task *hostconn.Task) error {
		defer task.Output.Close()

		serve(id, task)

		return nil
	}

	_, created := call(t, subject.ContainerCreate, fmt.Sprintf(mainStream, tty, stdin))
	_, failed := call(t, subject.ContainerStart, start)

	if created != worked || failed != worked {
		t.Fatalf("create %s, start %s", created, failed)
	}

	return subject, daemon, ended
}

func writePieces(process hostconn.Process, pieces []string, pauses []int) error {
	for i, piece := range pieces {
		if pauses[i] > 0 {
			time.Sleep(time.Duration(pauses[i]) * time.Millisecond)
		}

		_, err := process.Write([]byte(piece))
		if err != nil {
			return err //nolint:wrapcheck // Reported by the test.
		}
	}

	return process.CloseWrite() //nolint:wrapcheck // Reported by the test.
}

func TestMainInput(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		alphabet := rapid.RuneFrom([]rune("abcd01\n"))
		pieces := rapid.SliceOfN(rapid.StringOfN(alphabet, 1, 32, 32), 0, 6).Draw(run, "pieces")
		pauses := rapid.SliceOfN(rapid.IntRange(0, 2), len(pieces), len(pieces)).Draw(run, "pauses")
		want, got, wrote := strings.Join(pieces, ""), make(chan string, 1), make(chan error, 1)

		_, _, ended := startMain(
			t, false, true, "cat >&2; exit 5", streamed, func(_ string, task *hostconn.Task) {
				go func() { wrote <- writePieces(task.Process, pieces, pauses) }()

				got <- collect(t, task)
			},
		)

		gotText, exit, err := <-got, <-ended, <-wrote
		expected := fmt.Sprintf("0 %s, EOF, true 5", want)

		if err != nil || gotText != expected || value(exit.Code) != 5 {
			run.Fatalf("got %q, write %v, exit %v, want %q", gotText, err, exit.Code, expected)
		}
	})
}

func serveMainTTY(t *testing.T, task *hostconn.Task, release <-chan struct{}, out chan<- string) {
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

func checkExecs(t *testing.T, subject *Workload, daemon *first, done <-chan struct{}) {
	t.Helper()

	for _, wantTTY := range []bool{false, true} {
		params := fmt.Sprintf(`{"id":"e-%t","command":{"args":["true"]},"tty":%t,`+
			`"tunnel":{"id":"o","input_id":"i"}}`, wantTTY, wantTTY)
		_, err := call(t, subject.Exec, params)

		if err != worked {
			t.Fatalf("exec tty=%t failed: %s", wantTTY, err)
		}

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

	out, execDone, release := make(chan string, 1), make(chan struct{}), make(chan struct{})
	serve := func(id string, task *hostconn.Task) {
		if id != "one" {
			_ = collect(t, task)

			execDone <- struct{}{}

			return
		}

		serveMainTTY(t, task, release, out)
	}
	subject, daemon, ended := startMain(
		t, true, true, `stty size; read -r _; stty size; exit 7`, ttyStart, serve,
	)

	again, repeated := call(t, subject.ContainerStart, ttyStart)
	if again.Started || repeated != worked {
		t.Fatalf("repeat: %v %s", again, repeated)
	}

	checkExecs(t, subject, daemon, execDone)
	close(release)

	got, exit := <-out, <-ended
	if !strings.Contains(got, "37 91\n") || !strings.Contains(got, "40 120\n") ||
		value(exit.Code) != 7 {
		t.Fatalf("got %q exit %v", got, exit.Code)
	}
}

func TestMainWithoutInput(t *testing.T) {
	t.Parallel()

	got, wrote := make(chan string, 1), make(chan error, 1)
	_, _, ended := startMain(t, false, false, "cat", streamed, func(_ string, task *hostconn.Task) {
		_, err := task.Process.Write([]byte("secret"))

		wrote <- err

		got <- collect(t, task)
	})

	if !errors.Is(<-wrote, errNoInput) || <-got != "0 , EOF, true 0" || value((<-ended).Code) != 0 {
		t.Fatal("process 1 received unexpected input")
	}
}

func TestMainFullInput(t *testing.T) {
	t.Parallel()

	blocked := make(chan error, 1)
	subject, daemon, _ := startMain(
		t, false, true, "exec sleep 60", streamed, func(_ string, task *hostconn.Task) {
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

	subject, daemon, _ := workload(t)
	subject.Logs, daemon.created = t.TempDir(), true
	daemon.resize = func(context.Context, uint32, uint32) error {
		if linger {
			daemon.pid *= -1 // Guest's own pidfd signal misses, so containerd's kill decides.
		}

		return io.ErrNoProgress
	}

	if linger {
		daemon.fails.Store("kill", syscall.EIO)
	}

	_, _ = call(t, subject.ContainerCreate, fmt.Sprintf(mainStream, true, true))
	_, failed := call(t, subject.ContainerStart, ttyStart)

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
