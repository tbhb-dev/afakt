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

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	worked      = "<nil>" // what call returns without an error
	startedOnce = "container_started"
	onlyMain    = "1 3 1" // what left returns if only process 1 is there, with its log and pipes
)

// request is for an exec of a program with an ID.
const request = `{"id":%q,"command":{"args":[%q]}}`

// started is a workload whose process 1 runs.
func started(t *testing.T, logs string) (*Workload, *first) {
	t.Helper()

	subject, daemon := workload(t)
	subject.Logs = logs

	_ = createContainer(t, subject, strings.Replace(command, "/src", "/usr", 1))
	_, _ = startContainer(t, subject, `{"name":"main","task_id":"one"}`)

	return subject, daemon
}

// feed gives a command the input "hello", and sends what comes of it.
func feed(t *testing.T, served chan<- string) func(workloads.GuestTask) {
	t.Helper()

	return func(task workloads.GuestTask) {
		_, _ = task.Process.Write([]byte("hello"))
		_ = task.Process.CloseWrite()

		served <- collect(t, task)
	}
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

// execOnce runs the command of this number, reads what comes of it, and reports whether it had a handle.
func execOnce(t *testing.T, subject *Workload, served chan string, number int) bool {
	t.Helper()

	const show = `echo "$PWD $HOME $A" >&2`

	test := [][3]string{
		{"printf out", `]},"tty":true,"tty_size":{"width":80,"height":24}`, "3 , EOF, true 0"},
		{"printf out; printf oops >&2; exit 3", `]}`, "3 oops, EOF, true 3"},
		{"cat >&2", `]}`, "0 hello, EOF, true 0"},
		{"exec 2>/dev/null; nosuch", `]}`, "0 , EOF, true 127"},
		{show, `]}`, "0 /usr /home/run spec\n, EOF, true 0"},
		{show, `],"dir":"/","env":["A=own"]}`, "0 / /home/run own\n, EOF, true 0"},
	}[(number+3)%6]
	commandID := strconv.Itoa(number)
	params := strings.Replace(fmt.Sprintf(request, commandID, test[0]), `]}`, test[1], 1)

	result, failed := execCommand(t, subject, params)
	if !result {
		t.Fatal("not started", failed)
	}

	command, _ := serve(t, subject, commandID, feed(t, served)).Process.(*running)

	got := <-served
	if got != test[2] {
		t.Fatal("got", got, "not", test[2])
	}

	synctest.Wait()

	had := command.handle != nil
	if command.handle.Close() == nil {
		t.Fatal("the handle of a command was still open")
	}

	return had
}

// Each command has an ID of its own, and keeps it after its end, but nothing else
// of it stays once its output is read. The bubble only ends once every goroutine
// has.
func TestExec(t *testing.T) {
	t.Parallel()

	logs := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		subject, daemon := started(t, logs)
		served, handles := make(chan string, 1), 0

		for number := range 1000 {
			if execOnce(t, subject, served, number) {
				handles++
			}
		}

		last := daemon.described

		seen := fmt.Sprint(last.Args, last.Cwd, last.User, last.NoNewPrivileges,
			last.Capabilities, last.Terminal, last.ConsoleSize, " left ", left(subject, daemon))
		if seen != `[/.afakt/bin/afakt-entrypoint {"dir":"/usr","command":["printf out"]}]/`+
			`{1000 1000 <nil> [1000] } true &{[] [] [] [] []} true &{24 80} left 1 3 1001` || handles == 0 {
			t.Error("got", seen, "with handles", handles)
		}

		daemon.exit(0)
	})
}

func TestExecRefusals(t *testing.T) {
	t.Parallel()

	fresh, _ := workload(t)
	subject, daemon := started(t, t.TempDir())
	quick, got := fmt.Sprintf(request, "a", "exit 0"), ""
	ask := func(subject *Workload, params string) bool {
		begun, refusal := execCommand(t, subject, params)
		got += refusal + ","

		return begun
	}

	ask(fresh, quick)
	_ = createContainer(t, fresh, held)
	ask(fresh, quick)
	ask(subject, strings.Replace(quick, "{", `{"container":"other",`, 1))
	ask(subject, strings.Replace(quick, `"a"`, `"one"`, 1))

	daemon.starting = func() error {
		// The other one still starts, and then fails. The same request would wait for it.
		ask(subject, fmt.Sprintf(request, "a", "exit 1"))

		return io.ErrNoProgress
	}

	ask(subject, quick)

	remains := left(subject, daemon)
	daemon.starting = nil

	// A repeat of a command starts nothing, and its ID is for no other command.
	once := ask(subject, fmt.Sprintf(request, "b", "exit 0"))
	twice := ask(subject, fmt.Sprintf(request, "b", "exit 0"))
	ask(subject, fmt.Sprintf(request, "b", "exit 1"))

	daemon.exit(0)
	exited(t, subject)
	ask(subject, quick)

	_ = subject.Stop(t.Context())
	ask(subject, quick)

	if got != "no_such_container,container_not_running,no_such_container,task_exists,"+
		"task_exists,start the command: "+io.ErrNoProgress.Error()+",<nil>,<nil>,task_exists,"+
		"container_not_running,shutting_down," || remains != onlyMain || !once || twice {
		t.Error("got", got, "left", remains, once, twice)
	}
}

// Stop gives up on starts that hang. Once they succeed, their processes end,
// because Stop has canceled them.
func TestStopStarts(t *testing.T) {
	t.Parallel()

	for stage, want := range []string{"0 0 0", "0 0 0", "1 3 1"} {
		subject, daemon := workload(t)
		hanging, succeed := make(chan struct{}), make(chan struct{})
		hang := func() error {
			hanging <- struct{}{}

			<-succeed

			return nil
		}
		calls := []func(int){
			func(int) { _ = createContainer(t, subject, held) },
			func(int) { _, _ = startContainer(t, subject, streamed) },
			func(id int) {
				_, _ = execCommand(
					t,
					subject,
					fmt.Sprintf(request, strconv.Itoa(id), "exec sleep 60"),
				)
			},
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
			_, refusal = execCommand(t, subject, elsewhere)
		}

		close(succeed)

		stopped := subject.Stop(t.Context())

		running.Wait()

		if remains := left(subject, daemon); late == nil || stopped != nil || remains != want {
			t.Error(stage, "got", late, stopped, remains)
		}
	}
}

// elsewhere is a command for another container, which is never started.
const elsewhere = `{"container":"other"}`

// stopping stops the workload during a start, and returns once that's canceled.
// The channel gets what Stop returns.
func stopping(t *testing.T, subject *Workload) <-chan error {
	t.Helper()

	stopped := make(chan error, 1)

	go func() { stopped <- subject.Stop(t.Context()) }()

	for refusal := ""; !strings.HasPrefix(refusal, "shut"); {
		_, refusal = execCommand(t, subject, elsewhere)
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
			subject, daemon := started(t, logs)
			defer daemon.exit(0)

			var stopped <-chan error

			daemon.fails.Store(test.broken, syscall.EIO)
			daemon.starting = func() error {
				stopped = stopping(t, subject)
				// The guest's own KILL misses: no handle opens for such a number.
				subject.tasks["a"].Process.(*first).pid *= -1 //nolint:errcheck,forcetypeassert,nilaway // It's there.

				return nil
			}

			_, _ = execCommand(t, subject, fmt.Sprintf(request, "a", "exec sleep 60"))
			canceled, again, remains := <-stopped, subject.Stop(t.Context()), left(subject, daemon)

			if !errors.Is(canceled, errLingers) || !errors.Is(again, errLingers) ||
				remains != "2 3 2" {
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

	failed := sendSignal(t, subject, `{"task_id":"a","signal":"HUP"}`)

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
	if ended != nil || refused != "2 3 2" || last != nil || deleted != onlyMain {
		t.Error("then", ended, refused, last, deleted)
	}
}

// Stop ends the process of a failed start while that start still deletes it. Only
// one of them deletes it: another command could have the ID and its files by then.
func TestDeletedOnce(t *testing.T) {
	t.Parallel()

	logs := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		subject, daemon := started(t, logs)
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

		_, _ = execCommand(t, subject, fmt.Sprintf(request, "a", "exec sleep 60"))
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

	subject, daemon := started(t, t.TempDir())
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

		_, _ = execCommand(t, subject, fmt.Sprintf(request, "a", program))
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

// refusedDelete is a command whose start and deletion fail so, and what two of them answer.
type refusedDelete struct {
	id, want      string
	start, answer error
}

func (test refusedDelete) run(t *testing.T, subject *Workload, daemon *first, served chan string) {
	t.Helper()

	daemon.fails.Store("delete", test.answer)
	daemon.starting = func() error { return test.start }

	var got [2]string

	for try := range got {
		program := "exit 0"
		if try > 0 && test.id != "failed-gone" { // Another command with the ID.
			program = "exit 1"
		}

		var begun bool

		begun, got[try] = execCommand(t, subject, fmt.Sprintf(request, test.id, program))

		if begun {
			serve(t, subject, test.id, feed(t, served))
			<-served
		}

		synctest.Wait() // Nothing more happens to the command.
	}

	signaled := sendSignal(t, subject, fmt.Sprintf(`{"task_id":%q,"signal":"INT"}`, test.id))
	ended := test.start == nil // Its ID is still in use, but it has ended.

	if strings.Join(got[:], " ") != test.want || (signaled == worked) != ended {
		t.Error(test.id, "got", got, signaled)
	}

	if test.start == nil {
		again, repeated := execCommand(t, subject, fmt.Sprintf(request, test.id, "exit 0"))
		if again || repeated != worked {
			t.Error(test.id, "repeated", again, repeated)
		}
	}
}

// An ID is for no other command while containerd still has it, and after a start
// that succeeded, ever.
func TestRefusedDelete(t *testing.T) {
	t.Parallel()

	const start = "start the command: "

	logs := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		subject, daemon := started(t, logs)
		served := make(chan string, 1)

		for _, test := range []refusedDelete{
			{"kept", "<nil> task_exists", nil, syscall.EIO},
			{"gone", "<nil> task_exists", nil, errGone},
			{"failed-kept", start + "EOF task_exists", io.EOF, syscall.EIO},
			{"failed-gone", start + "EOF " + start + "EOF", io.EOF, errGone},
		} {
			test.run(t, subject, daemon, served)
		}

		daemon.exit(0)

		subject, daemon = workload(t)
		daemon.begin = func() error { return io.EOF }
		daemon.fails.Store("delete", syscall.EIO)

		_ = createContainer(t, subject, held)
		_, _ = startContainer(t, subject, `{"name":"main"}`)

		_, other := startContainer(t, subject, `{"name":"main","task_id":"one"}`)
		if other != startedOnce {
			t.Error("process 1: got", other)
		}
	})
}

func TestSignal(t *testing.T) {
	t.Parallel()

	fresh, _ := workload(t)
	subject, daemon := started(t, t.TempDir())
	served := make(chan string, 1)
	got := ""
	ask := func(subject *Workload, target, signal string) {
		got += sendSignal(t, subject, fmt.Sprintf(`{%s,"signal":%q}`, target, signal)) + ","
	}

	const container, task = `"container":"main"`, `"task_id":"a"`

	ask(fresh, container, "TERM")
	_ = createContainer(t, fresh, held)
	ask(fresh, container, "TERM")
	_, _ = startContainer(t, fresh, `{"name":"main"}`)
	// Its process 1 has no ID, and nothing names it by the empty one.
	ask(fresh, `"task_id":""`, "TERM")
	ask(subject, `"container":"other"`, "TERM")
	ask(subject, task, "TERM")
	ask(subject, container, "NOPE") // The HTTP API refuses the other names that it doesn't have.

	_, _ = execCommand(t, subject, fmt.Sprintf(request, "a", "exec sleep 60"))
	serve(t, subject, "a", feed(t, served))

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
	exited(t, subject)
	ask(subject, container, interrupt) // It has just ended.

	if got != "no_such_container,container_not_running,no_such_task,"+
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
			subject, daemon := workload(t)
			begun, answers := make(chan error, 1), make(chan string, waits)
			daemon.begin = func() error { return <-begun }
			ask := func() {
				result, failed := startContainer(t, subject, start)
				answers <- fmt.Sprint(result, " ", failed)
			}

			_ = createContainer(t, subject, held)

			go ask()
			go ask()

			synctest.Wait()

			go func() {
				answers <- "signal " + sendSignal(t, subject, `{"container":"main","signal":"TERM"}`)
			}()

			_, other := startContainer(t, subject, `{"name":"main","task_id":"one"}`)
			limited, cancel := context.WithTimeout(t.Context(), time.Minute)
			late := subject.SignalContainer(limited, "main", interrupt)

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

			_, again := startContainer(t, subject, start)
			if again != worked {
				t.Error("again:", again)
			}

			daemon.exit(0)
		})
	}
}
