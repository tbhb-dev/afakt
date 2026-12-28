// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Tests the unexported cgroup steps.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"
)

// runScript runs a script in a session of its own, and returns once it has printed a line.
func runScript(ctx context.Context, t *testing.T, script, arg string) *exec.Cmd {
	t.Helper()

	//nolint:gosec // Fixed test scripts.
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script, "sh", arg)
	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.Setsid = true

	ready, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	_, err = bufio.NewReader(ready).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}

	return cmd
}

// container starts a process and lists it in a cgroup below a fake root. The
// listing stays after the process ends, so a stop also reaches the kill.
func container(t *testing.T, script string) (string, *exec.Cmd) {
	t.Helper()

	cmd := runScript(t.Context(), t, script, "")
	root := t.TempDir()
	group := filepath.Join(root, "default", "job")

	err := os.MkdirAll(group, 0o700)
	if err == nil {
		pid := []byte(strconv.Itoa(cmd.Process.Pid) + "\n")
		err = os.WriteFile(filepath.Join(group, "cgroup.procs"), pid, private)
	}

	if err != nil {
		t.Fatal(err)
	}

	return root, cmd
}

func TestStopContainersTerminatesThenKills(t *testing.T) {
	t.Parallel()

	root, cmd := container(t, "echo ready; exec sleep 60")
	start := time.Now()

	const grace = 200 * time.Millisecond

	stopped := StopContainers(root, grace, Held{Holder: 0, Commands: nil})

	took := time.Since(start)
	_ = cmd.Wait()

	status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok || status.Signal() != syscall.SIGTERM {
		t.Fatal("expected TERM, got", cmd.ProcessState)
	}

	//nolint:gosec // Inside the test's own folder.
	killed, err := os.ReadFile(filepath.Join(root, "default", "cgroup.kill"))
	if err != nil || string(killed) != "1" {
		t.Fatalf("leftover cgroup wasn't killed: %q, %v", killed, err)
	}

	// A save must not go on while the listing still has a process.
	if !errors.Is(stopped, errSurvived) {
		t.Error("a listed process is no error:", stopped)
	}

	// The wait is bounded even though the listing never empties.
	if took < grace || took > grace+killWait+time.Second {
		t.Fatal("stop took", took)
	}
}

func TestStopContainersSparesRootCgroup(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	pid := []byte(strconv.Itoa(os.Getpid()))

	err := os.WriteFile(filepath.Join(root, "cgroup.procs"), pid, private)
	if err != nil {
		t.Fatal(err)
	}

	if found := members(root); len(found) != 0 {
		t.Fatal("listed the root cgroup's processes", found)
	}

	// It would end this test if it signaled the root cgroup.
	err = StopContainers(root, time.Second, Held{Holder: 0, Commands: nil})
	if err != nil {
		t.Error(err)
	}
}

// never is longer than any stop takes.
const never = time.Hour

// fake is a process of a made-up container. The one at index 0 is its process 1,
// which takes all others with it when it ends. Its pid is its index plus 2.
type fake struct {
	after    time.Duration // from its TERM to its end, or of a helper from its start
	slow     time.Duration // what the delivery of its TERM takes
	born     time.Duration // never for a helper until its command gets TERM
	command  bool          // an exec command that runs when the stop begins
	parent   int           // the pid of a helper's command
	survives bool          // a KILL and the end of process 1
	terms    []time.Duration
	initial  bool // it got TERM before the container was listed again
}

// newFake is a process that runs when the stop begins, and ends after its TERM.
func newFake(command bool, after time.Duration) fake {
	var made fake

	made.command, made.after = command, after

	return made
}

// virtual is the processes of a made-up container, in a synctest bubble.
type virtual struct {
	start  time.Time
	all    []fake
	listed []time.Duration // when each list was made
	killed time.Duration
}

// natural is when a process ends if nothing else ends it.
func (v *virtual) natural(process fake) time.Duration {
	switch {
	case process.parent != 0:
		return process.born + process.after
	case len(process.terms) > 0:
		return process.terms[0] + process.after
	default:
		return never
	}
}

// cut is when a KILL or the end of process 1 ends a process.
func (v *virtual) cut(process fake) time.Duration {
	if process.survives {
		return never
	}

	return min(v.natural(v.all[0]), v.killed)
}

func (v *virtual) end(process fake) time.Duration {
	return min(v.natural(process), v.cut(process))
}

func (v *virtual) list() []int {
	now := time.Since(v.start)
	v.listed = append(v.listed, now)

	var pids []int

	for index, process := range v.all {
		if process.born <= now && v.end(process) > now {
			pids = append(pids, index+2)
		}
	}

	return pids
}

func (v *virtual) terminate(pid int) {
	process := &v.all[pid-2]

	time.Sleep(process.slow)

	now := time.Since(v.start)
	alive := v.end(*process) > now
	process.initial = len(v.listed) == 1
	process.terms = append(process.terms, now)

	for index := range v.all {
		if alive && v.all[index].parent == pid && len(process.terms) == 1 {
			v.all[index].born = now // Its handler starts it.
		}
	}
}

func (v *virtual) kill() { v.killed = time.Since(v.start) }

// cutOff reports whether a running command, or its helper while it waits for
// that, lost a part of the grace period.
func (v *virtual) cutOff(process fake, deadline time.Duration) bool {
	cut := v.cut(process)
	waits := process.command || process.parent != 0 && process.born < cut &&
		v.end(v.all[process.parent-2]) > cut

	return waits && cut < min(v.natural(process), deadline)
}

// withinPoll reports whether at is from, or at most a poll after it.
func withinPoll(at, from time.Duration) bool {
	return at >= from && at <= from+eventPoll
}

// misordered reports whether process 1 didn't get TERM within a poll of the end
// of the last command, or of the deadline if that came first.
func (v *virtual) misordered(finished, deadline time.Duration) bool {
	terms := v.all[0].terms

	return finished >= 0 && (len(terms) == 0 || !withinPoll(terms[0], min(finished, deadline)))
}

// endings is how the processes of a container ended.
type endings struct {
	finished time.Duration // the last running command, or -1 without one
	empty    time.Duration // the last process
	survivor bool          // one could survive a KILL
}

// eachWrong checks every process.
func (v *virtual) eachWrong(hold bool, forbid func(bool, string, ...any)) endings {
	all := endings{finished: -1, empty: 0, survivor: false}

	for index, process := range v.all {
		all.survivor = all.survivor || process.survives

		if process.born < never {
			all.empty = max(all.empty, v.end(process))
		}

		if process.command {
			all.finished = max(all.finished, v.natural(process))
		}

		forbid(len(process.terms) > 1 || process.parent != 0 && len(process.terms) > 0,
			"process %d got TERM at %v", index+2, process.terms)
		forbid(!hold && process.parent == 0 && !process.initial,
			"process %d got no TERM at first", index+2)
		forbid(hold && v.cutOff(process, v.listed[1]+grace),
			"process %d was cut off at %v", index+2, v.cut(process))
	}

	return all
}

// wrongs is what a stop did that it must not do.
func (v *virtual) wrongs(hold bool, stopped error, took time.Duration) []string {
	var wrong []string

	forbid := func(bad bool, format string, args ...any) {
		if bad {
			wrong = append(wrong, fmt.Sprintf(format, args...))
		}
	}
	all := v.eachWrong(hold, forbid)
	deadline, left := v.listed[1]+grace, len(v.list()) // The second list follows the first TERMs.

	forbid(hold && v.misordered(all.finished, deadline),
		"commands ended at %v, and process 1 got TERM at %v", all.finished, v.all[0].terms)
	forbid(v.killed != never && !withinPoll(v.killed, deadline),
		"killed at %v, with the deadline at %v", v.killed, deadline)
	forbid(stopped == nil && (left > 0 || !withinPoll(took, all.empty)),
		"saved at %v with %d left, empty at %v", took, left, all.empty)
	forbid(stopped != nil && (left == 0 || !all.survivor || !errors.Is(stopped, errSurvived) ||
		!withinPoll(took, v.killed+killWait)),
		"%v at %v with %d left, killed at %v", stopped, took, left, v.killed)

	return wrong
}

const grace = 500 * time.Millisecond

// simulate stops a made-up container. Without hold it has a main command.
func simulate(t *testing.T, hold bool, processes []fake) (*virtual, time.Duration, []string) {
	t.Helper()

	took, wrong := time.Duration(0), []string(nil)
	made := &virtual{start: time.Time{}, all: processes, listed: nil, killed: never}

	synctest.Test(t, func(*testing.T) {
		made.start = time.Now() // The bubble's clock.
		tracked := Held{Holder: 0, Commands: nil}

		for index, process := range processes {
			if hold && process.command {
				tracked.Commands = append(tracked.Commands, index+2)
			}
		}

		if hold {
			tracked.Holder = 2
		}

		stopped := stop(made, grace, tracked)
		took = time.Since(made.start)
		wrong = made.wrongs(hold, stopped, took)
	})

	return made, took, wrong
}

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/guest/runtime:runtime_test --test_arg=-rapid.seed=SEED
func TestStopGivesTime(t *testing.T) {
	t.Parallel()

	const milli = time.Millisecond

	rapid.Check(t, func(run *rapid.T) {
		hold := rapid.Bool().Draw(run, "held")

		_, _, wrong := simulate(t, hold, draw(run))
		if len(wrong) > 0 {
			run.Fatal(wrong)
		}
	})

	main, orphan := newFake(false, 0), newFake(false, never)
	slow := newFake(true, 450*milli)
	slow.slow = 60 * milli

	// The first process is catatonit, in a held container.
	for _, test := range []struct {
		name   string
		all    []fake
		killed bool
		by     time.Duration // when the stop has returned
	}{
		{"slow delivery", []fake{main, slow}, false, 520 * milli},
		{
			"ignores TERM", // such as an interactive shell
			[]fake{newFake(false, 30*milli), newFake(true, never)},
			true, grace + eventPoll,
		},
		{"idle", []fake{main}, false, 0},
		{"idle with an orphan", []fake{main, orphan}, false, 0},
		{
			"command leaves an orphan",
			[]fake{main, newFake(true, 100*milli), orphan},
			false, 100*milli + eventPoll,
		},
	} {
		made, took, wrong := simulate(t, true, test.all)
		if len(wrong) > 0 || (made.killed != never) != test.killed || took > test.by {
			t.Error(test.name, wrong, "killed at", made.killed, "took", took)
		}
	}
}

// draw makes up the processes of a container.
func draw(run *rapid.T) []fake {
	const milli = time.Millisecond

	delays := rapid.SampledFrom([]time.Duration{0, 200 * milli, 450 * milli, 700 * milli, never})
	one := rapid.SampledFrom([]time.Duration{0, 30 * milli, never}).Draw(run, "process 1")
	processes := []fake{newFake(false, one)}

	for range rapid.IntRange(0, 3).Draw(run, "commands") {
		command := newFake(true, delays.Draw(run, "after"))
		command.survives = rapid.IntRange(0, 9).Draw(run, "survives") == 9
		processes = append(processes, command)

		if rapid.Bool().Draw(run, "helper") {
			helper := newFake(false, delays.Draw(run, "helper after"))
			helper.parent, helper.born = len(processes)+1, never
			processes = append(processes, helper)
		}
	}

	orphan := rapid.SampledFrom([]time.Duration{0, never})
	for range rapid.IntRange(0, 2).Draw(run, "orphans") {
		processes = append(processes, newFake(false, orphan.Draw(run, "orphan after")))
	}

	return processes
}

// child runs a script in a session of its own, waits until it's ready, and lists
// it in a cgroup of its own below root until it has ended. The function waits for
// that end, and returns when it was.
func child(
	ctx context.Context, t *testing.T, root, script, arg string,
) (int, func() time.Time) {
	t.Helper()

	// A shell runs its trap only once the command in front has ended.
	cmd := runScript(ctx, t, script+`echo ready; while :; do sleep 0.01; done`, arg)
	group := filepath.Join(root, "default", strconv.Itoa(cmd.Process.Pid))
	procs := filepath.Join(group, "cgroup.procs")
	err := errors.Join(
		os.MkdirAll(group, 0o700),
		os.WriteFile(procs, []byte(strconv.Itoa(cmd.Process.Pid)), private),
	)

	done, ended := make(chan struct{}), time.Time{}

	go func() {
		defer close(done)

		_ = cmd.Wait()
		ended = time.Now() // before the stop can see that it has ended
		_ = os.Remove(procs)
	}()

	t.Cleanup(func() { _ = cmd.Process.Kill(); <-done })

	if err != nil {
		t.Fatal(err)
	}

	wait := func() time.Time {
		<-done

		return ended
	}

	return cmd.Process.Pid, wait
}

// It needs real processes, because it shows that the signals reach them, and in
// which order (go-testing-023). The holder ends the command as soon as it gets
// TERM, as the kernel does when process 1 ends. TestStopGivesTime has the
// deadlines.
func TestStopContainersCompletesCommand(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)

	root, marks := t.TempDir(), t.TempDir()
	works := `trap 'echo received >>"$1"; sleep 0.2; echo done >>"$1"; exit 0' TERM; `
	job, jobEnded := child(ctx, t, root, works, filepath.Join(marks, "mark"))
	ends := `trap 'kill -9 -"$1" "$1" 2>/dev/null; exit 0' TERM; `
	holder, holderEnded := child(ctx, t, root, ends, strconv.Itoa(job))

	// The long grace keeps a slow machine from failing the test.
	stopped := StopContainers(root, 5*time.Second, Held{Holder: holder, Commands: []int{job}})
	first, last := jobEnded(), holderEnded()
	written, err := fs.ReadFile(os.DirFS(marks), "mark")
	_, killed := os.Stat(filepath.Join(root, "default", "cgroup.kill"))

	if stopped != nil || err != nil || string(written) != "received\ndone\n" ||
		!first.Before(last) || !errors.Is(killed, fs.ErrNotExist) {
		t.Error("got", stopped, err, string(written), first, last, killed)
	}
}
