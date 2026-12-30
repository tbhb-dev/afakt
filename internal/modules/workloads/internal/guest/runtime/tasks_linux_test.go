// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hostconn"
)

const (
	worked      = "<nil>" // what call returns without an error
	startedOnce = "container_started"
	onlyMain    = "1 0 1" // what left returns if only process 1 is there
)

// request is for an exec of a program with an ID.
const request = `{"id":%q,"command":{"args":[%q]},"tunnel":{"id":"out","input_id":"in"}}`

// started is a workload whose process 1 runs, and what comes of each command,
// which gets the input "hello".
func started(t *testing.T, logs string) (*Workload, *first, chan string) {
	t.Helper()

	subject, daemon, _ := workload(t)
	served := make(chan string, 1)
	subject.Logs = logs
	subject.Exited = func(guestv1.ContainerExitedParams) { served <- "" }
	subject.Serve = func(_ string, _ guestv1.ExecTunnel, task *hostconn.Task) error {
		_, _ = task.Process.Write([]byte("hello"))
		_ = task.Process.CloseWrite()

		served <- collect(t, task)

		return nil
	}

	_, _ = call(t, subject.ContainerCreate, strings.Replace(command, "/src", "/usr", 1))
	_, _ = call(t, subject.ContainerStart, `{"name":"main","task_id":"one"}`)

	return subject, daemon, served
}

// left counts the processes that containerd knows, their files, and the IDs in use.
func left(subject *Workload, daemon *first) string {
	records := 0

	daemon.records.Range(func(any, any) bool { records++; return true }) //nolint:nlreturn // Short.

	files, _ := os.ReadDir(subject.Logs)

	subject.mu.Lock()
	defer subject.mu.Unlock()

	return fmt.Sprint(records, len(files), len(subject.tasks))
}

// The commands have the same ID, each once nothing is left of the last one. The
// bubble only ends once every goroutine has.
func TestExec(t *testing.T) {
	t.Parallel()

	const show = `echo "$PWD $HOME $A" >&2`

	logs := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		subject, daemon, served := started(t, logs)
		serve, command, handles := subject.Serve, new(running), 0
		subject.Serve = func(id string, tunnel guestv1.ExecTunnel, task *hostconn.Task) error {
			command, _ = task.Process.(*running)

			return serve(id, tunnel, task)
		}

		for number := range 1000 {
			test := [][3]string{
				{"printf out", `]},"tty":true,"tty_size":{"width":80,"height":24}`, "3 , EOF, true 0"},
				{"printf out; printf oops >&2; exit 3", `]}`, "3 oops, EOF, true 3"},
				{"cat >&2", `]}`, "0 hello, EOF, true 0"},
				{"exec 2>/dev/null; nosuch", `]}`, "0 , EOF, true 127"},
				{show, `]}`, "0 /usr /home/run spec\n, EOF, true 0"},
				{show, `],"dir":"/","env":["A=own"]}`, "0 / /home/run own\n, EOF, true 0"},
			}[(number+3)%6]
			params := strings.Replace(fmt.Sprintf(request, "a", test[0]), `]}`, test[1], 1)
			result, failed := call(t, subject.Exec, params)

			if !result.Started || <-served != test[2] {
				t.Fatal("not", test[2], failed)
			}

			synctest.Wait()

			if command.handle != nil {
				handles++
			}

			if command.handle.Close() == nil {
				t.Fatal("the handle of a command was still open")
			}
		}

		last := daemon.described

		seen := fmt.Sprint(last.Args, last.Cwd, last.User, last.NoNewPrivileges,
			last.Capabilities, last.Terminal, last.ConsoleSize, " left ", left(subject, daemon))
		if seen != `[/.afakt/bin/afakt-launch {"dir":"/usr","command":["printf out"]}]/`+
			`{1000 1000 <nil> [1000] } true &{[] [] [] [] []} true &{24 80} left 1 0 1` || handles == 0 {
			t.Error("got", seen, "with handles", handles)
		}

		daemon.exit(0)
	})
}

func TestExecRefusals(t *testing.T) {
	t.Parallel()

	fresh, _, _ := workload(t)
	subject, daemon, served := started(t, t.TempDir())
	quick, got := fmt.Sprintf(request, "a", "exit 0"), ""
	ask := func(subject *Workload, params string) {
		_, refusal := call(t, subject.Exec, params)
		got += refusal + ","
	}

	ask(fresh, quick)
	_, _ = call(t, fresh.ContainerCreate, held)
	ask(fresh, quick)
	ask(subject, strings.Replace(quick, "{", `{"container":"other",`, 1))
	ask(subject, `{"id":"a","command":{"args":["true"]}}`)
	ask(subject, strings.Replace(quick, `"a"`, `"one"`, 1))

	daemon.starting = func() error {
		ask(subject, quick) // The other one still starts, and then fails.

		return io.ErrNoProgress
	}

	ask(subject, quick)

	remains := left(subject, daemon)

	daemon.exit(0)
	<-served
	ask(subject, quick)

	_ = subject.Stop(t.Context())
	ask(subject, quick)

	if got != "no_such_container,container_not_running,no_such_container,tunnel_required,task_exists,"+
		"task_exists,start the command: "+io.ErrNoProgress.Error()+",container_not_running,shutting_down," ||
		remains != onlyMain {
		t.Error("got", got, "left", remains)
	}
}

// Stop gives up on starts that hang. Once they succeed, their processes end,
// because Stop has canceled them.
func TestStopStarts(t *testing.T) {
	t.Parallel()

	for stage, want := range []string{"0 0 0", "0 0 0", "1 3 1"} {
		subject, daemon, _ := workload(t)
		subject.Logs = t.TempDir()
		subject.Serve = func(string, guestv1.ExecTunnel, *hostconn.Task) error { return nil }
		hanging, succeed := make(chan struct{}), make(chan struct{})
		hang := func() error {
			hanging <- struct{}{}

			<-succeed

			return nil
		}
		calls := []func(int){
			func(int) { _, _ = call(t, subject.ContainerCreate, held) },
			func(int) { _, _ = call(t, subject.ContainerStart, streamed) },
			func(id int) { _, _ = call(t, subject.Exec, fmt.Sprintf(request, strconv.Itoa(id), "exec sleep 60")) },
		}

		for _, before := range calls[:stage] {
			before(0)
		}

		daemon.starting, daemon.program = hang, "exec sleep 60"
		subject.Prepare = func(string) error { return hang() }

		var running sync.WaitGroup

		for id := range []int{1, 1, 16}[stage] {
			running.Go(func() { calls[stage](id) })

			<-hanging
		}

		// The pipes and processes are real, so the time is too.
		limited, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		late := subject.Stop(limited)

		cancel()

		// It has canceled the starts once it refuses others.
		for refusal := ""; stage > 0 && !strings.HasPrefix(refusal, "shut"); {
			_, refusal = call(t, subject.Exec, `{}`)
		}

		close(succeed)

		stopped := subject.Stop(t.Context())

		running.Wait()

		if remains := left(subject, daemon); late == nil || stopped != nil || remains != want {
			t.Error(stage, "got", late, stopped, remains)
		}
	}
}

// stopping stops the workload during a start, and returns once that's canceled.
// The channel gets what Stop returns.
func stopping(t *testing.T, subject *Workload) <-chan error {
	t.Helper()

	stopped := make(chan error, 1)

	go func() { stopped <- subject.Stop(t.Context()) }()

	for refusal := ""; !strings.HasPrefix(refusal, "shut"); {
		_, refusal = call(t, subject.Exec, `{}`)
	}

	return stopped
}

// A save must not begin while the process of a canceled start may run. A signal
// can still end that, and so does a later Stop, once containerd works again.
func TestStopFails(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ broken, signal string }{{"kill", ""}, {"wait", ""}, {"kill", hangUp}} {
		logs := t.TempDir()

		synctest.Test(t, func(t *testing.T) {
			subject, daemon, _ := started(t, logs)
			defer daemon.exit(0)

			var stopped <-chan error

			daemon.fails.Store(test.broken, syscall.EIO)
			daemon.starting = func() error {
				stopped = stopping(t, subject)
				// The guest's own KILL misses: no handle opens for such a number.
				subject.tasks["a"].Process.(*first).pid *= -1 //nolint:errcheck,forcetypeassert,nilaway // It's there.

				return nil
			}

			_, _ = call(t, subject.Exec, fmt.Sprintf(request, "a", "exec sleep 60"))
			canceled, again, remains := <-stopped, subject.Stop(t.Context()), left(subject, daemon)

			if !errors.Is(canceled, errLingers) || !errors.Is(again, errLingers) ||
				remains != "2 0 2" {
				t.Error(test, "got", canceled, again, remains)
			}

			daemon.fails.Delete(test.broken)

			if test.signal != "" {
				signalCanceled(t, subject)
			}

			stopAgain(t, subject, daemon, test.signal != "")
		})
	}
}

func signalCanceled(t *testing.T, subject *Workload) {
	t.Helper()

	if command := subject.tasks["a"]; command != nil { // The signal needs a handle.
		command.Process.(*first).pid *= -1 //nolint:errcheck,forcetypeassert // The stand-in's.
		_ = command.open()
	}

	_, failed := call(t, subject.Signal, `{"task_id":"a","signal":"HUP"}`)

	if command := subject.tasks["a"]; failed == worked && command != nil {
		process, _ := command.Process.(*first)
		<-process.exited

		if process.code == 0 {
			t.Error("the process ended by itself")
		}

		return
	}

	t.Error("signaled", failed)
}

// stopAgain stops the workload twice. The first time, containerd ends the process,
// but doesn't delete it. With lost, it does, and only its answer gets lost.
func stopAgain(t *testing.T, subject *Workload, daemon *first, lost bool) {
	t.Helper()

	daemon.fails.Store("delete", syscall.EIO)

	ended := subject.Stop(t.Context()) // The end is enough for a save.

	synctest.Wait()

	refused := left(subject, daemon)

	if command := subject.tasks["a"]; lost && command != nil {
		daemon.records.Delete(command.Process)
	}

	daemon.fails.Delete("delete")

	last := subject.Stop(t.Context())

	synctest.Wait()

	deleted := left(subject, daemon)
	if ended != nil || refused != "2 0 2" || last != nil || deleted != onlyMain {
		t.Error("then", ended, refused, last, deleted)
	}
}

// Stop ends the process of a failed start while that start still deletes it. Only
// one of them deletes it: another command could have the ID and its files by then.
func TestDeletedOnce(t *testing.T) {
	t.Parallel()

	logs := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		subject, daemon, _ := started(t, logs)
		defer daemon.exit(0)

		var (
			stopped <-chan error
			deletes atomic.Int32
		)

		daemon.fails.Store("kill", syscall.EIO)
		daemon.killed = func() { daemon.fails.Delete("kill") } // The next one works.
		daemon.deletes = func() {
			deletes.Add(1)
			time.Sleep(time.Minute) // Everything else gets as far as it can.
		}
		daemon.starting = func() error {
			stopped = stopping(t, subject)

			return nil
		}

		_, _ = call(t, subject.Exec, fmt.Sprintf(request, "a", "exec sleep 60"))
		ended := <-stopped

		time.Sleep(time.Hour)

		count, remains := deletes.Load(), left(subject, daemon)
		if ended != nil || count != 1 || remains != onlyMain {
			t.Error("got", ended, count, remains)
		}
	})
}

// What a canceled command left running holds its output open. Stop doesn't wait
// for that, and StopContainers ends it.
func TestCanceledChild(t *testing.T) {
	t.Parallel()

	subject, daemon, _ := started(t, t.TempDir())
	root, stops, done := t.TempDir(), make(chan (<-chan error), 1), make(chan struct{})
	group := filepath.Join(root, "default", "job")
	_ = os.MkdirAll(group, 0o700)

	daemon.starting = func() error {
		for len(members(root)) == 0 { //nolint:revive // The child lists itself.
		}

		stops <- stopping(t, subject)

		return nil
	}

	// With a session of its own, it doesn't get the KILL for the command.
	program := "setsid sh -c 'echo $$ >" + group + "/cgroup.procs; exec sleep 60' & exec sleep 60"

	go func() {
		defer close(done)

		_, _ = call(t, subject.Exec, fmt.Sprintf(request, "a", program))
	}()

	stopped := <-<-stops
	held := left(subject, daemon)

	_ = StopContainers(root, 0, Held{Holder: 0, Commands: nil}) // The list still has the child.

	<-done // The command's output has ended, and so has the child.

	remains := left(subject, daemon)
	if stopped != nil || !strings.HasPrefix(held, "2 ") || remains != onlyMain {
		t.Error("got", stopped, "held", held, "left", remains)
	}
}

// An ID isn't free while containerd still has it.
func TestRefusedDelete(t *testing.T) {
	t.Parallel()

	const start = "start the command: "

	logs := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		subject, daemon, served := started(t, logs)

		for name, test := range map[string]struct{ start, answer error }{
			"<nil> task_exists":            {nil, syscall.EIO},
			"<nil> <nil>":                  {nil, errGone},
			start + "EOF task_exists":      {io.EOF, syscall.EIO},
			start + "EOF " + start + "EOF": {io.EOF, errGone},
		} {
			daemon.fails.Store("delete", test.answer)
			daemon.starting = func() error { return test.start }

			var got [2]string

			for try := range got {
				_, got[try] = call(t, subject.Exec, fmt.Sprintf(request, name, "exit 0"))

				synctest.Wait() // Nothing more happens to the command.

				if got[try] == worked {
					<-served
				}
			}

			signal := fmt.Sprintf(`{"task_id":%q,"signal":"INT"}`, name)
			_, signaled := call(t, subject.Signal, signal)
			ended := name == "<nil> task_exists" // Its ID is still in use, but it has ended.

			if strings.Join(got[:], " ") != name || (signaled == worked) != ended {
				t.Error(name, "got", got, signaled)
			}
		}

		daemon.exit(0)

		subject, daemon, _ = workload(t)
		daemon.begin = func() error { return io.EOF }
		daemon.fails.Store("delete", syscall.EIO)

		_, _ = call(t, subject.ContainerCreate, held)
		_, _ = call(t, subject.ContainerStart, `{"name":"main"}`)

		_, other := call(t, subject.ContainerStart, `{"name":"main","task_id":"one"}`)
		if other != startedOnce {
			t.Error("process 1: got", other)
		}
	})
}

func TestSignal(t *testing.T) {
	t.Parallel()

	fresh, _, _ := workload(t)
	subject, daemon, served := started(t, t.TempDir())
	got := ""
	ask := func(subject *Workload, target, signal string) {
		_, answer := call(t, subject.Signal, fmt.Sprintf(`{%s,"signal":%q}`, target, signal))
		got += answer + ","
	}

	const container, task = `"container":"main"`, `"task_id":"a"`

	ask(fresh, container, "TERM")
	_, _ = call(t, fresh.ContainerCreate, held)
	ask(fresh, container, "TERM")
	_, _ = call(t, fresh.ContainerStart, `{"name":"main"}`)
	ask(fresh, `"task_id":null`, "TERM") // Its process 1 has no ID either.
	ask(fresh, `"task_id":""`, "TERM")
	ask(subject, `"container":"other"`, "TERM")
	ask(subject, task, "TERM")
	ask(subject, container, "STOP")

	_, _ = call(t, subject.Exec, fmt.Sprintf(request, "a", "exec sleep 60"))

	ask(subject, container, hangUp)
	ask(subject, task, "KILL")
	<-served
	ask(subject, `"task_id":"one"`, resized)

	pipe, other, _ := os.Pipe()
	defer func() { _ = other.Close() }()

	subject.main.handle = pipe // It's no process.

	ask(subject, container, interrupt)

	_ = pipe.Close() // As forget does.

	ask(subject, container, interrupt)
	daemon.exit(0)
	<-served
	ask(subject, container, interrupt) // It has just ended.

	if got != "no_such_container,container_not_running,invalid_params,invalid_params,"+
		"no_such_container,no_such_task,bad_signal,"+
		"<nil>,<nil>,<nil>,signal the process: bad file descriptor,<nil>,<nil>," {
		t.Error("got", got)
	}
}

// Signal and a repeated container.start wait for the start that runs.
func TestDuringStart(t *testing.T) {
	t.Parallel()

	const start = `{"name":"main"}`

	for failure, want := range map[error]string{
		nil: "[false <nil> signal <nil> true <nil>]",
		io.EOF: "[false start process 1: EOF false start process 1: EOF " +
			"signal container_not_running]",
	} {
		synctest.Test(t, func(t *testing.T) {
			subject, daemon, _ := workload(t)
			begun, answers := make(chan error, 1), make(chan string, waits)
			daemon.begin = func() error { return <-begun }
			ask := func() {
				result, failed := call(t, subject.ContainerStart, start)
				answers <- fmt.Sprint(result.Started, " ", failed)
			}

			_, _ = call(t, subject.ContainerCreate, held)

			go ask()
			go ask()

			synctest.Wait()

			go func() {
				_, failed := call(t, subject.Signal, `{"container":"main","signal":"TERM"}`)
				answers <- "signal " + failed
			}()

			_, other := call(t, subject.ContainerStart, `{"name":"main","task_id":"one"}`)
			limited, cancel := context.WithTimeout(t.Context(), time.Minute)
			_, late := subject.Signal(limited, guestv1.SignalParams{
				UnderscoreMeta: nil, Container: new("main"), TaskId: nil, Signal: interrupt,
			})

			cancel()

			early := len(answers)

			begun <- failure

			got := []string{<-answers, <-answers, <-answers}
			slices.Sort(got)

			if fmt.Sprint(got) != want || other != startedOnce || early != 0 ||
				!errors.Is(late, context.DeadlineExceeded) {
				t.Error("got", got, other, late, early)
			}

			begun <- nil // For a start after the failed one.

			_, again := call(t, subject.ContainerStart, start)
			if again != worked {
				t.Error("again:", again)
			}

			daemon.exit(0)
		})
	}
}
