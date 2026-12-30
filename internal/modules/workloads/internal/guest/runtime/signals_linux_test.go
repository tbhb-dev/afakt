// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hostconn"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/guest/runtime:runtime_test --test_arg=-rapid.seed=SEED

// How a shell starts a program. In the background, it makes the program ignore
// INT. With setsid, the program has a session and a process group of its own.
const (
	foreground = "%s; "
	background = "%s & "
	apart      = "setsid %s & "
)

// The signals that the tests treat in a special way.
const (
	interrupt = "INT"
	hangUp    = "HUP"
	resized   = "WINCH"
)

// killed is how long a process has to end after its signal.
const killed = time.Second

// relative is a process of a command: its first one, or one that this started.
type relative struct {
	start string // empty for the first one
	pidfd int
	ended bool // what the model says
}

// household is a workload with commands of more than one process.
type household struct {
	*Workload

	daemon *first
	pipe   string // Each process writes its number there.
	pids   *bufio.Reader
}

func newHousehold(t *testing.T) *household {
	t.Helper()

	subject, daemon, _ := started(t, t.TempDir())
	subject.Serve = func(string, guestv1.ExecTunnel, *hostconn.Task) error { return nil }
	pipe := t.TempDir() + "/pids"

	err := unix.Mkfifo(pipe, private)
	if err != nil {
		t.Fatal(err)
	}

	pids, err := os.OpenFile(pipe, os.O_RDWR, 0) //nolint:gosec // The test's own.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = pids.Close() })

	return &household{subject, daemon, pipe, bufio.NewReader(pids)}
}

// program is a shell script that starts others, and then does the rest. Each
// process says its place in the list and its number.
func (h *household) program(starts []string, rest string) string {
	var script strings.Builder

	_, _ = script.WriteString("echo 0 $$ >" + h.pipe + "; ")

	for index, start := range starts {
		child := fmt.Sprintf("sh -c 'echo %d $$ >%s; exec sleep 60'", index+1, h.pipe)
		_, _ = fmt.Fprintf(&script, start, child)
	}

	return script.String() + rest
}

// relatives waits until all processes of a program run.
func (h *household) relatives(t *testing.T, starts []string) []relative {
	t.Helper()

	family := make([]relative, len(starts)+1)

	for range family {
		var place, pid int

		_, err := fmt.Fscanln(h.pids, &place, &pid)
		if err != nil {
			t.Fatal(err)
		}

		family[place].pidfd, err = unix.PidfdOpen(pid, 0)
		if place > 0 {
			family[place].start = starts[place-1]
		}

		if err != nil && !errors.Is(err, unix.ESRCH) {
			t.Fatal(err)
		}

		family[place].ended = err != nil
	}

	return family
}

// begin starts a command, and returns its processes.
func (h *household) begin(
	t *testing.T, name string, starts []string, before, rest string,
) []relative {
	t.Helper()

	_, failed := call(t, h.Exec, fmt.Sprintf(request, name, before+h.program(starts, rest)))
	if failed != worked {
		t.Fatal(failed)
	}

	return h.relatives(t, starts)
}

// send signals a container or a command.
func (h *household) send(t *testing.T, target, name, signal string) string {
	t.Helper()

	_, answer := call(t, h.Signal, fmt.Sprintf(`{%q:%q,"signal":%q}`, target, name, signal))

	return answer
}

// ended waits up to limit for the end of a process.
func ended(process relative, limit time.Duration) bool {
	//nolint:gosec // A descriptor fits in 32 bits.
	fds := []unix.PollFd{{Fd: int32(process.pidfd), Events: unix.POLLIN, Revents: 0}}

	for {
		count, err := unix.Poll(fds, int(limit.Milliseconds()))
		if !errors.Is(err, unix.EINTR) {
			return count == 1
		}
	}
}

// wrong compares the processes with the model, and returns what's different.
func wrong(families ...[]relative) string {
	var got strings.Builder

	// All signals have arrived, so the processes that go on share this time.
	settled := 10 * time.Millisecond

	for number, family := range families {
		for place, process := range family {
			if process.pidfd <= 0 {
				continue
			}

			limit := killed
			if !process.ended {
				limit, settled = settled, 0
			}

			if ended(process, limit) != process.ended {
				fmt.Fprintf(&got, "process %d of command %d (%q) should have ended: %v; ",
					place, number, process.start, process.ended)
			}
		}
	}

	return got.String()
}

// clean ends the processes that are left.
func clean(families ...[]relative) {
	for _, family := range families {
		for _, process := range family {
			if process.pidfd > 0 {
				_ = unix.PidfdSendSignal(process.pidfd, unix.SIGKILL, nil, 0)
				_ = unix.Close(process.pidfd)
			}
		}
	}
}

// after is the model: what a signal to a command leaves of its processes.
func after(family []relative, signal string) {
	if family[0].ended || signal == resized { // By default, WINCH ends nothing.
		return
	}

	for place := range family {
		start := family[place].start
		if start != apart && (start != background || signal != interrupt) {
			family[place].ended = true
		}
	}
}

// Commands run beside each other, and get signals. Some have ended by then, but
// what they started still runs. A signal ends the processes in the group of its
// command, and no other, and none once the command has ended.
func TestSignalGroup(t *testing.T) {
	t.Parallel()

	home, commands := newHousehold(t), 0
	defer home.daemon.exit(0)

	const end = "end" // The first process ends by itself.

	rapid.Check(t, func(run *rapid.T) {
		starts := rapid.SliceOfN(rapid.SampledFrom([]string{background, apart}), 0, 3)
		families := make([][]relative, 0, 3)

		defer func() { clean(families...) }()

		for range rapid.IntRange(1, 3).Draw(run, "commands") {
			commands++
			families = append(families, home.begin(t, strconv.Itoa(commands),
				append(starts.Draw(run, "starts"), foreground), "", "true"))
		}

		for range rapid.IntRange(1, 6).Draw(run, "steps") {
			target := rapid.IntRange(0, len(families)-1).Draw(run, "command")
			step := rapid.SampledFrom([]string{
				end, interrupt, "TERM", hangUp, "KILL", resized,
			}).Draw(run, "step")
			family := families[target]

			if step == end {
				_ = unix.PidfdSendSignal(family[0].pidfd, unix.SIGKILL, nil, 0)
				family[0].ended = true
			} else {
				_ = home.send(t, "task_id", strconv.Itoa(commands-len(families)+target+1), step)
				after(family, step)
			}

			if got := wrong(families...); got != "" {
				run.Fatal(got)
			}
		}
	})
}

// A command ends, and is gone before containerd has answered its start. The ID
// stays in use, because its children hold the output open. They get no signal.
func TestSignalAfterEnd(t *testing.T) {
	t.Parallel()

	home := newHousehold(t)
	defer home.daemon.exit(0)

	home.daemon.starting = func() error {
		home.daemon.records.Range(func(process, _ any) bool {
			if command, _ := process.(*first); command != home.daemon {
				<-command.exited
			}

			return true
		})

		return nil
	}

	family := home.begin(t, "a", []string{background, apart}, "", "exit 3")
	defer clean(family)

	answer := home.send(t, "task_id", "a", "KILL")
	if got := wrong(family); answer != worked || !family[0].ended || got != "" {
		t.Error("got", answer, got)
	}
}

// What ignores INT and TERM still ends with KILL.
func TestKillGroup(t *testing.T) {
	t.Parallel()

	home := newHousehold(t)
	defer home.daemon.exit(0)

	family := home.begin(t, "a", []string{background, foreground}, "trap '' INT TERM; ", "true")
	defer clean(family)

	got := home.send(t, "task_id", "a", interrupt)
	got += home.send(t, "task_id", "a", "TERM") + wrong(family)

	for place := range family {
		family[place].ended = true
	}

	got += home.send(t, "task_id", "a", "KILL") + wrong(family)
	if got != worked+worked+worked {
		t.Error("got", got)
	}
}

// Process 1 decides itself how its children end. Only INT is for all of them.
func TestSignalMain(t *testing.T) {
	t.Parallel()

	for _, signal := range []string{"TERM", hangUp, "KILL", interrupt} {
		home, starts := newHousehold(t), []string{background, apart, foreground}
		home.daemon.exit(0) // The one of the household runs nothing.

		subject, daemon, _ := workload(t)
		subject.Logs, subject.Serve = t.TempDir(), home.Serve
		home.Workload, daemon.program = subject, home.program(starts, "true")

		_, _ = call(t, subject.ContainerCreate, held)
		_, started := call(t, subject.ContainerStart, streamed)

		family := home.relatives(t, starts)
		answer := home.send(t, "container", "main", signal)

		if signal == interrupt {
			after(family, signal)
		}

		family[0].ended = true

		// The children get none either once process 1 has ended.
		got := wrong(family) + home.send(t, "container", "main", interrupt) + wrong(family)
		if started != worked || answer != worked || got != worked {
			t.Error(signal, "got", started, answer, got)
		}

		clean(family)
	}
}

// A cancel ends the running command of its own request, and its process group. One
// for no request, or for another one, has no effect, not even on what has none.
func TestCancelRequest(t *testing.T) {
	t.Parallel()

	home, starts := newHousehold(t), []string{background, apart, foreground}
	defer home.daemon.exit(0)

	canceled := home.begin(t, "a", starts, "", "true")
	other := home.begin(t, "b", starts, "", "true")

	defer clean(canceled, other)

	home.tasks["a"].request = "c_1" //nolint:nilaway // The begin above put it there.

	for range 10 { // It could find any of those without a request.
		home.Cancel("")
		home.Cancel("c_2")
	}

	got := wrong(canceled, other)

	home.Cancel("c_1")
	after(canceled, "KILL")

	got += wrong(canceled, other)

	// An exec that comes too late isn't even checked.
	ended, cancel := context.WithCancel(t.Context())
	cancel()

	_, late := home.Exec(ended, guestv1.ExecParams{}) //nolint:exhaustruct_v5 // It's never valid.
	if got != "" || !errors.Is(late, context.Canceled) {
		t.Error("got", got, late)
	}
}
