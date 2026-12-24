// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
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
		}

		last := daemon.described

		seen := fmt.Sprint(last.Args, last.Cwd, last.User, last.NoNewPrivileges,
			last.Capabilities, last.Terminal, last.ConsoleSize, " left ", left(subject, daemon))
		if seen != `[/.afakt/bin/afakt-launch {"dir":"/usr","command":["printf out"]}]/`+
			`{1000 1000 <nil> [1000] } true &{[] [] [] [] []} true &{24 80} left 1 0 1` {
			t.Error("got", seen)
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
		remains != "1 0 1" {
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
