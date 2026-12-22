// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cloudhypervisor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// The shell's offset for the exit status of a signaled process.
const signalStatus = 128

// The errortype analyzer needs this to know how unix.Errno is used.
var _ error = unix.Errno(0)

// vm is the launcher's process tree. The launcher becomes bubblewrap, whose
// child is the first process of a PID namespace with Cloud Hypervisor in it.
// When that child ends, the kernel has ended everything in the namespace.
type vm struct {
	files    folder
	listener net.Listener
	output   *console
	exited   chan workload.VMExit
	done     chan struct{} // Closed once nothing of the VM is left.

	mu        sync.Mutex
	process   *os.Process
	children  map[int]int // Process ID to pidfd, for bubblewrap's children.
	destroyed bool
	ended     bool

	// Set before done closes.
	status  int
	cleanup error
}

func newVM(files folder, listener net.Listener, output *console) *vm {
	return &vm{
		files: files, listener: listener, output: output,
		exited: make(chan workload.VMExit, 1), done: make(chan struct{}),
		mu: sync.Mutex{}, process: nil, children: map[int]int{},
		destroyed: false, ended: false, status: 0, cleanup: nil,
	}
}

// Guest is where the guest connects.
func (v *vm) Guest() net.Listener { return v.listener }

// Exited delivers one value once nothing of the VM is left.
func (v *vm) Exited() <-chan workload.VMExit { return v.exited }

// Destroy kills the VM and waits until no process and no socket of it is left.
func (v *vm) Destroy(ctx context.Context) error {
	v.mu.Lock()
	v.destroyed = v.destroyed || !v.ended
	v.mu.Unlock()

	err := v.kill()

	select {
	case <-v.done:
		return errors.Join(err, v.cleanup)
	case <-ctx.Done():
		return errors.Join(err, fmt.Errorf("destroy the VM: %w", ctx.Err()))
	}
}

// start runs cmd on a goroutine that holds one thread until the process has
// ended. Linux ties the parent-death signal to the starting thread, so a thread
// that ended early would take the VM with it.
func (v *vm) start(cmd *exec.Cmd) error {
	started := make(chan error, 1)

	go func() {
		// Never unlocked: the thread ends with this goroutine.
		runtime.LockOSThread()

		err := cmd.Start()
		if err == nil {
			v.mu.Lock()
			v.process = cmd.Process
			v.mu.Unlock()
		}

		started <- err

		if err != nil {
			return
		}

		// Returns once the process has exited and nothing holds the console pipe.
		// The process state says how it ended.
		_ = cmd.Wait()

		v.finish(cmd.ProcessState)
	}()

	return <-started
}

// holdChildren opens a pidfd for each child of bubblewrap that it doesn't hold.
func (v *vm) holdChildren() error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.ended {
		return nil
	}

	pids, err := childrenOf(v.process.Pid)
	if err != nil {
		return err
	}

	opened := map[int]int{}

	for _, pid := range pids {
		if _, held := v.children[pid]; held {
			continue
		}

		pidfd, err := unix.PidfdOpen(pid, 0)
		if errors.Is(err, unix.ESRCH) {
			continue
		}

		if err != nil {
			return fmt.Errorf("open process %d: %w", pid, err)
		}

		opened[pid] = pidfd
	}

	// Once the parent is reaped, its ID and the list may be another process's.
	alive := v.process.Signal(syscall.Signal(0)) == nil

	for pid, fd := range opened {
		if alive {
			v.children[pid] = fd
		} else {
			_ = unix.Close(fd)
		}
	}

	return nil
}

// kill ends every process of the VM, and doesn't wait.
func (v *vm) kill() error {
	held := v.holdChildren()

	v.mu.Lock()
	defer v.mu.Unlock()

	if v.ended {
		return nil
	}

	for _, fd := range v.children {
		// A process that already ended needs no signal.
		_ = unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0)
	}

	// Its own parent-death signal ends any child that wasn't listed.
	err := v.process.Kill()
	if errors.Is(err, os.ErrProcessDone) {
		err = nil
	}

	return errors.Join(held, err)
}

// finish waits for the rest of the process tree, removes the VM's sockets and
// folders, and reports the end.
func (v *vm) finish(state *os.ProcessState) {
	v.mu.Lock()

	for _, fd := range v.children {
		// The process that was started can end while its child is still exiting.
		_ = unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0)
		awaitExit(fd)
		_ = unix.Close(fd)
	}

	v.children, v.ended = nil, true
	destroyed := v.destroyed
	v.mu.Unlock()

	v.status = exitStatus(state)

	reason := workload.VMFailed

	switch {
	case destroyed:
		reason = workload.VMDestroyed
	case v.status == 0:
		reason = workload.VMStopped
	}

	err := v.listener.Close()
	if errors.Is(err, net.ErrClosed) {
		err = nil
	}

	v.cleanup = errors.Join(err, v.output.Close(), v.files.remove())
	v.exited <- workload.VMExit{Status: v.status, Reason: reason}

	close(v.done)
}

// awaitExit returns once the process behind the pidfd has exited.
func awaitExit(fd int) {
	//nolint:gosec // A descriptor fits in 32 bits.
	poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN, Revents: 0}}

	for {
		_, err := unix.Poll(poll, -1)
		if !errors.Is(err, unix.EINTR) {
			return
		}
	}
}

func exitStatus(state *os.ProcessState) int {
	wait, ok := state.Sys().(syscall.WaitStatus)
	if ok && wait.Signaled() {
		return signalStatus + int(wait.Signal())
	}

	return state.ExitCode()
}

// childrenOf lists the children of every thread of a process.
func childrenOf(pid int) ([]int, error) {
	lists, err := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", pid))
	if err != nil {
		return nil, fmt.Errorf("list the threads of %d: %w", pid, err)
	}

	var pids []int

	for _, list := range lists {
		data, err := os.ReadFile(list) //nolint:gosec // A proc file.
		// The thread ended since the listing.
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ESRCH) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("list the children of %d: %w", pid, err)
		}

		for field := range strings.FieldsSeq(string(data)) {
			child, err := strconv.Atoi(field)
			if err != nil {
				return nil, fmt.Errorf("list the children of %d: %w", pid, err)
			}

			pids = append(pids, child)
		}
	}

	return pids, nil
}
