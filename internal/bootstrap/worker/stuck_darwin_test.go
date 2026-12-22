// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const goneLimit = 5 * time.Second

// wedge runs in the guest's root, outside any container. It stops the agent or
// hangs the kernel when the workload asks. The kernel ignores SIGSTOP sent to
// PID 1 from inside the guest, so the freezer stops the agent instead.
const wedge = `cat >/new/tmp/wedge.sh <<'WEDGE'
: >/tmp/wedge.up
while [ ! -s /work/workspace/wedge ]; do sleep 0.2; done
sleep 1
case $(cat /work/workspace/wedge) in
agent)
	mkdir /sys/fs/cgroup/wedge
	echo 1 >/sys/fs/cgroup/wedge/cgroup.procs
	echo 1 >/sys/fs/cgroup/wedge/cgroup.freeze
	;;
kernel)
	# This kernel has no SysRq. Running out of memory panics it instead, and
	# with no panic timeout it loops in panic() for good.
	echo 0 >/proc/sys/kernel/panic
	echo 2 >/proc/sys/vm/panic_on_oom
	/bin/busybox mount -t tmpfs -o size=16g wedge /tmp
	/bin/busybox cat /dev/zero >/tmp/fill
	;;
esac
WEDGE
/new/bin/busybox chroot /new /bin/sh /tmp/wedge.sh </dev/null >/dev/null 2>&1 &
# switch_root removes what the line above still needs, so wait for the watcher.
while [ ! -e /new/tmp/wedge.up ]; do sleep 0.1; done
exec switch_root`

// wedgeFixture copies the assets and appends a changed /init to the initrd. The
// kernel unpacks the appended archive last, so its /init wins.
func wedgeFixture(t *testing.T) (vmprovider.Provider, workload.WorkloadSpec) {
	t.Helper()

	provider, spec := vzFixture(t)
	dir, err := os.MkdirTemp("/tmp", "wedge") //nolint:usetesting // Socket path limit.
	check(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	for _, name := range []string{"kernel", "base", "oci", "scratch", "workspace.ext4", "workspaces"} {
		check(t, os.Symlink(filepath.Join(provider.Assets, name), filepath.Join(dir, name)))
	}

	const build = `set -e
cd "$2"
mkdir tree
cd tree
gzip -dc "$1/initrd" | cpio -idm init ./init
WEDGE="$3" awk '/^exec switch_root/ { print ENVIRON["WEDGE"] substr($0, 17); next } { print }' init >new
cat new >init
grep -q wedge.sh init
echo init | cpio -o -H newc | gzip -c >../extra
cat "$1/initrd" ../extra >../initrd`

	//nolint:gosec // Fixed script over the operator's test assets.
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", build, "sh",
		provider.Assets, dir, wedge)

	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build initrd: %v: %s", err, output)
	}

	provider.Assets, provider.State = dir, filepath.Join(dir, "run")

	return provider, spec
}

// holders lists the processes that have one of the workload's files open,
// which includes the Virtualization.framework process that runs its VM.
func holders(t *testing.T, provider vmprovider.Provider) []int {
	t.Helper()

	files, err := filepath.Glob(filepath.Join(provider.State, "*", "scratch"))
	check(t, err)

	if len(files) == 0 {
		return nil
	}

	args := append([]string{"-t", "--"}, files...)

	//nolint:gosec // Paths inside the test state directory.
	output, _ := exec.CommandContext(t.Context(), "/usr/sbin/lsof", args...).Output()

	var pids []int

	for field := range strings.FieldsSeq(string(output)) {
		pid, err := strconv.Atoi(field)
		check(t, err)

		pids = append(pids, pid)
	}

	return pids
}

// remaining lists the given processes and the supervisor session's members
// that still run.
func remaining(t *testing.T, leader int, pids []int) []int {
	t.Helper()

	var left []int

	for _, pid := range pids {
		if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			left = append(left, pid)
		}
	}

	output, err := exec.CommandContext(t.Context(), "/bin/ps", "-axo", "pid=").Output()
	check(t, err)

	for field := range strings.FieldsSeq(string(output)) {
		pid, err := strconv.Atoi(field)
		check(t, err)

		// The syscall package has the number but no wrapper for getsid.
		session, _, errno := syscall.Syscall(syscall.SYS_GETSID, uintptr(pid), 0, 0)
		if errno == 0 && int(session) == leader {
			left = append(left, pid)
		}
	}

	return left
}

func waitGone(t *testing.T, leader int, pids []int, deadline time.Time) {
	t.Helper()

	for left := remaining(t, leader, pids); len(left) != 0; left = remaining(t, leader, pids) {
		if time.Now().After(deadline) {
			t.Fatalf("still running: %v", left)
		}

		time.Sleep(20 * time.Millisecond)
	}
}

func stuckRuns(t *testing.T) int {
	t.Helper()

	value := os.Getenv("AFAKT_STUCK_RUNS")
	if value == "" {
		return 1
	}

	runs, err := strconv.Atoi(value)
	check(t, err)

	return runs
}

// heartbeat records when a workload last wrote.
type heartbeat struct{ last atomic.Int64 }

func (h *heartbeat) Write(data []byte) (int, error) {
	h.last.Store(time.Now().UnixNano())

	return len(data), nil
}

// silent reports that the workload wrote and then stopped for this long.
func (h *heartbeat) silent(quiet time.Duration) bool {
	last := h.last.Load()

	return last != 0 && time.Since(time.Unix(0, last)) >= quiet
}

// stuck launches a guest and breaks it in the named way.
//
//nolint:ireturn // The fixture uses the Guest port returned by Provider.
func stuck(
	t *testing.T, provider vmprovider.Provider, spec workload.WorkloadSpec, how string,
) port.Guest {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	guest, err := provider.Launch(ctx, spec)
	if err != nil || guest == nil {
		t.Errorf("launch: %v", err)

		return nil
	}

	t.Cleanup(func() { _ = guest.Kill(context.Background()) })

	if how == "supervisor" {
		check(t, supervisor(t, provider).Signal(syscall.SIGSTOP))

		return guest
	}

	// Watch a stream that's already open. A new one, such as a health check,
	// times out in a second and makes the supervisor end the guest by itself.
	var beats heartbeat

	script := "echo " + how + " >/workspace/wedge; while :; do echo; sleep 0.1; done"
	_, err = guest.Start(t.Context(), shell(script), &beats, os.Stderr)
	check(t, err)

	for !beats.silent(time.Second) {
		if ctx.Err() != nil {
			t.Fatal("guest never stuck")
		}

		time.Sleep(50 * time.Millisecond)
	}

	return guest
}

// stopStuck stops one stuck guest and returns how long it took to be gone.
func stopStuck(
	t *testing.T, provider vmprovider.Provider, guest port.Guest, operation string,
) time.Duration {
	t.Helper()

	leader := supervisor(t, provider).Pid
	pids := append(holders(t, provider), leader)

	if len(pids) < 2 {
		t.Fatalf("expected a supervisor and a VM process, got %v", pids)
	}

	start := time.Now()

	var err, want error
	if operation == "destroy" {
		err = guest.Kill(t.Context())
	} else {
		err, want = guest.Shutdown(t.Context()), workload.ErrUnsaved
	}

	waitGone(t, leader, pids, start.Add(goneLimit))

	took := time.Since(start)

	if !errors.Is(err, want) || took > goneLimit {
		t.Fatalf("%s: %v after %v", operation, err, took)
	}

	checkEmptyState(t, provider)
	t.Logf("gone in %v, error %v", took.Round(time.Millisecond), err)

	return took
}

// TestStuckGuest destroys and shuts down guests that can't answer. Each must be
// gone within five seconds.
//
//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestStuckGuest(t *testing.T) {
	provider, spec := wedgeFixture(t)

	for _, how := range []string{"agent", "kernel", "supervisor"} {
		for _, operation := range []string{"destroy", "shutdown"} {
			runStuck(t, provider, spec, how, operation)
		}
	}
}

func runStuck(
	t *testing.T, provider vmprovider.Provider, spec workload.WorkloadSpec, how, operation string,
) {
	t.Helper()

	var slowest time.Duration

	runs := stuckRuns(t)

	for run := 1; run <= runs; run++ {
		t.Logf("stuck %s, %s run %d", how, operation, run)

		guest := stuck(t, provider, spec, how)
		if guest == nil {
			return
		}

		slowest = max(slowest, stopStuck(t, provider, guest, operation))
	}

	t.Logf("stuck %s, %s: %d/%d gone, slowest %v", how, operation, runs, runs,
		slowest.Round(time.Millisecond))
}

var errTooLate = errors.New("launch finished before the stop")

type bootStep struct {
	name    string
	managed bool
	reached func(string) bool
	freeze  bool // Also stop the supervisor, so the worker has to end it.
}

func bootSteps(t *testing.T, provider vmprovider.Provider) []bootStep {
	t.Helper()

	file := func(name string) func(string) bool {
		return func(dir string) bool {
			_, err := os.Lstat(filepath.Join(dir, name))

			return err == nil
		}
	}
	logged := func(text string) func(string) bool {
		return func(dir string) bool {
			//nolint:gosec // Inside the test state directory.
			data, err := os.ReadFile(filepath.Join(dir, "supervisor.log"))

			return err == nil && strings.Contains(string(data), text)
		}
	}
	started := func(string) bool { return len(holders(t, provider)) > 0 }

	return []bootStep{
		{"spawned", false, file("process"), false},
		{"control socket open", false, file("control"), false},
		{"disks cloned", false, file("scratch"), false},
		{"VM started", false, started, false},
		{"clock synced", false, logged("SyncClock"), false},
		{"image ensured", false, logged("EnsureImage"), false},
		{"managed, spawned", true, file("process"), false},
		{"managed, fetching images", true, file("boot/manifest.json"), false},
		{"managed, fetching images longer", true, file("boot/oci"), false},
		{"managed, VM started", true, started, false},
		{"supervisor stuck, VM started", false, started, true},
		{"supervisor stuck, managed, fetching images", true, file("boot/manifest.json"), true},
	}
}

// TestStopDuringBoot cancels a launch as each boot step appears.
//
//nolint:paralleltest // Each VM uses the same fixture directory and host capacity.
func TestStopDuringBoot(t *testing.T) {
	provider, spec := vzFixture(t)

	for _, step := range bootSteps(t, provider) {
		stopAt(t, provider, spec, step)
	}
}

// awaitStep waits for a boot step and returns the supervisor's process ID.
func awaitStep(t *testing.T, provider vmprovider.Provider, step bootStep, result <-chan error) int {
	t.Helper()

	var dir string

	for dir == "" || !step.reached(dir) {
		paths, err := filepath.Glob(filepath.Join(provider.State, "*", "process"))
		check(t, err)

		if len(paths) == 1 {
			dir = filepath.Dir(paths[0])
		}

		select {
		case err := <-result:
			t.Fatalf("%s: never reached: %v", step.name, err)
		case <-time.After(time.Millisecond):
		}
	}

	//nolint:gosec // Inside the test state directory.
	data, err := os.ReadFile(filepath.Join(dir, "process"))
	check(t, err)

	leader, err := strconv.Atoi(strings.Fields(string(data))[0])
	check(t, err)

	return leader
}

func stopAt(t *testing.T, provider vmprovider.Provider, spec workload.WorkloadSpec, step bootStep) {
	t.Helper()

	current := spec
	if step.managed {
		current.ImageRef = "alpine"
		current.Owner = workload.Owner{WorkloadID: t.Name(), Generation: 1}
		current.Labels = map[string]string{"afakt.workload": t.Name()}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	result := make(chan error, 1)

	go func() {
		guest, err := provider.Launch(ctx, current)
		if err == nil {
			err = errors.Join(errTooLate, guest.Kill(context.WithoutCancel(ctx)))
		}

		result <- err
	}()

	leader := awaitStep(t, provider, step, result)

	if step.freeze {
		check(t, syscall.Kill(leader, syscall.SIGSTOP))
	}

	pids := append(holders(t, provider), leader)
	start := time.Now()

	cancel()

	err := <-result
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("%s: %v", step.name, err)
	}

	waitGone(t, leader, pids, start.Add(goneLimit))
	checkEmptyState(t, provider)
	t.Logf("stop at %q: gone in %v", step.name, time.Since(start).Round(time.Millisecond))
}
