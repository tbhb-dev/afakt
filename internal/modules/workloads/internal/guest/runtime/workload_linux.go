// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	passwd "github.com/moby/sys/user"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/entrypoint"
)

const (
	// noRules is a GuestLandlock without file rules.
	noRules = "none"
	// The reasons of a container's exit.
	exitedReason, lostReason = "exited", "lost"

	launcher = "/.afakt/bin/afakt-entrypoint"
	// catatonit is process 1 of a container that's held open without a command.
	catatonit = "/.afakt/bin/catatonit"
)

// Daemon is what a workload needs of containerd's client.
type Daemon interface {
	NewContainer(
		ctx context.Context, id string, opts ...client.NewContainerOpts,
	) (client.Container, error)
}

// Workload is the one container of a workload, behind the host's calls. Set the exported fields before the first call.
type Workload struct {
	Daemon Daemon
	Root   string // where Prepare puts the image's files
	// Prepare mounts the image on the named disk at Root, and gives the
	// workspace to the run user.
	Prepare func(disk string) error
	// Logs is the folder for the output of processes, on the scratch disk.
	Logs string
	// Workspace is the guest's folder that the container has as /workspace.
	Workspace string

	starts sync.WaitGroup // the starts that run; none begins once stopped is set

	mu        sync.Mutex // guards everything below, and no start holds it
	prepared  bool
	stopped   bool
	create    workloads.GuestContainer // the request that made container
	container client.Container
	start     workloads.GuestStart // the request that made main
	process   client.Task          // process 1

	exit     workloads.GuestContainerExit // of process 1, once reported is closed
	reported chan struct{}                // made with the container

	main *running // process 1 too, from its reservation on, also after its end
	// tasks has each command and process 1 by its ID, from its reservation on, also after its end. A failed start
	// leaves nothing. Process 1 can be without an ID.
	tasks map[string]*running
}

type refusalError string

func (reason refusalError) Error() string { return string(reason) }

func refused(kind workloads.GuestErrorKind, reason string) error {
	return &workloads.GuestError{Kind: kind, Reason: reason, Err: refusalError(reason)}
}

// CreateContainer creates the container, and starts nothing. It returns the limits that it applied.
func (w *Workload) CreateContainer(
	ctx context.Context, params workloads.GuestContainer,
) (workloads.GuestSecurity, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	applied := params.Security

	switch {
	case w.stopped:
		return applied, refused(workloads.GuestUnavailable, "shutting_down")
	case w.container != nil && reflect.DeepEqual(w.create, params):
		return applied, nil
	case w.container != nil:
		return applied, refused(workloads.GuestAlreadyExists, "container_exists")
	}

	err := w.prepareContainer(params)
	if err != nil {
		return applied, err
	}

	account := oci.WithUser(params.User)
	if params.Hold { // catatonit is no command of the image's user.
		account = oci.WithUIDGID(user, user)
	}

	spec := append(
		containerSpec(w.Root),
		oci.WithEnv(params.ImageEnv), account, mainProcess(params),
	)

	container, err := w.Daemon.NewContainer(ctx, params.Name, client.WithNewSpec(spec...))
	if errors.Is(err, oci.ErrNoUsersFound) || errors.Is(err, oci.ErrNoGroupsFound) {
		return applied, refused(workloads.GuestInvalid, "unknown_user")
	}

	if err != nil {
		return applied, fmt.Errorf("create the container: %w", err)
	}

	w.container, w.create, w.tasks = container, params, map[string]*running{}
	w.reported = make(chan struct{})

	return applied, nil
}

// ContainerExit returns what waits for the end of the container's process 1. It may be asked for before the start.
func (w *Workload) ContainerExit(
	_ context.Context, name string,
) (workloads.GuestExitWaiter, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.container == nil || name != w.create.Name {
		return nil, refused(workloads.GuestNotFound, "no_such_container")
	}

	reported := w.reported

	return func(ctx context.Context) (workloads.GuestContainerExit, error) {
		select {
		case <-reported:
		case <-ctx.Done():
			return workloads.GuestContainerExit{}, fmt.Errorf(
				"wait for the container: %w",
				ctx.Err(),
			)
		}

		w.mu.Lock()
		defer w.mu.Unlock()

		return w.exit, nil
	}, nil
}

// mainProcess sets what runs as process 1, without capabilities: catatonit, or
// the launcher, which becomes the command. It also adds afakt's variables, and
// the workload's after them, which override all others. Exec's commands use it too.
func mainProcess(params workloads.GuestContainer) oci.SpecOpts {
	return func(
		ctx context.Context, caller oci.Client, meta *containers.Container, spec *oci.Spec,
	) error {
		process, uid := spec.Process, spec.Process.User.UID

		err := oci.WithAdditionalGIDs(strconv.FormatUint(uint64(uid), 10))(ctx, caller, meta, spec)
		if err != nil {
			return fmt.Errorf("find the user's groups: %w", err)
		}

		home := homeFolder(spec.Root.Path, uid)
		process.Args = []string{catatonit, "-P"}

		if !params.Hold {
			argument, err := json.Marshal(entrypoint.Request{
				Dir: params.WorkingDir, Command: params.Args,
				Landlock: landlock(params.Security.Main, home), Terminal: params.TTY,
			})
			if err != nil {
				return fmt.Errorf("describe the command: %w", err)
			}

			process.Args = []string{launcher, string(argument)}
			if params.TTY {
				process.Terminal = true
			}
		}

		process.Cwd, process.NoNewPrivileges = "/", true
		process.Capabilities = new(specs.LinuxCapabilities)
		host, _ := os.Hostname()
		own := []string{"HOSTNAME=" + host, "HOME=" + home}
		process.Env = environment(process.Env, own, params.Env)

		return nil
	}
}

// landlock is the launcher's rules for a kind of task, or nil for none.
func landlock(rules workloads.GuestLandlock, home string) *entrypoint.Landlock {
	if rules == "" || rules == noRules {
		return nil
	}

	return &entrypoint.Landlock{
		Rules: string(rules), Home: home, WritePaths: []string{"/result"},
		RuntimeDir: "", ReadPaths: nil,
	}
}

// homeFolder is the home of a user in the image at root, or "/". HOME is always
// set, because runc reads the image's passwd file without it, however big that
// is.
func homeFolder(root string, account uint32) string {
	own := func(entry passwd.User) bool { return entry.Uid == int(account) }

	entry, _ := oci.UserFromPath(root, own) // empty without one

	return cmp.Or(entry.Home, "/")
}

// Stop makes all later calls fail, and cancels the starts that run. It returns once each start has a running process
// or none, or with ctx's error. If the
// process of a failed start may still run, each call tries again to end it. It's
// an error too if that fails. Stop ends no process that has started:
// StopContainers does.
func (w *Workload) Stop(ctx context.Context) error {
	settled := make(chan error, 1)

	go func() {
		w.mu.Lock() // A create can hold it for longer than ctx.

		w.stopped = true
		for _, task := range w.tasks {
			task.cancel() // It has no effect on a process that has started.
		}

		w.mu.Unlock()
		w.starts.Wait()

		settled <- w.endLingering(ctx)
	}()

	select {
	case err := <-settled:
		return err
	case <-ctx.Done():
		return fmt.Errorf("wait for starts: %w", ctx.Err())
	}
}

// Held is what StopContainers has to know of a held container. Call it only after
// Stop has returned nil. Stop waits for the starts, so failed and Process are
// safe to read then, as in endLingering.
func (w *Workload) Held() Held {
	w.mu.Lock()
	defer w.mu.Unlock()

	var held Held

	if !w.create.Hold || w.process == nil {
		return held
	}

	held.Holder = int(w.process.Pid())

	// A start that Stop waited for can still have settled open, so don't ask that.
	for _, task := range w.tasks {
		if task == w.main || task.failed != nil {
			continue
		}

		select {
		case <-task.ended: // What it left running can still hold its output open.
		default:
			held.Commands = append(held.Commands, int(task.Pid()))
		}
	}

	return held
}

func (w *Workload) prepareContainer(params workloads.GuestContainer) error {
	if !w.prepared {
		err := w.Prepare(params.Disk)
		if err != nil {
			return err
		}

		w.prepared = true
	}

	err := linkWorkspace(w.Root)
	if err != nil {
		return err
	}

	return writeCertificate(ownFolder, w.Root, params.CACertificate)
}

// endLingering tries again to end the processes of failed starts that may still
// run, and returns the errors of those that still may. It deletes the others
// without waiting for that, because their output can be held open.
func (w *Workload) endLingering(ctx context.Context) error {
	limited, cancel := context.WithCancel(ctx)
	defer cancel() // A failed kill leaves its wait behind.

	w.mu.Lock()
	tasks := slices.Collect(maps.Values(w.tasks))
	w.mu.Unlock()

	var all error

	for _, task := range tasks {
		if !errors.Is(task.failed, errLingers) {
			continue
		}

		err := kill(limited, task.Process)
		if err != nil {
			all = errors.Join(all, fmt.Errorf("end task %q: %w: %w", task.id, errLingers, err))
		} else {
			go w.forget(context.WithoutCancel(ctx), task)
		}
	}

	return all
}

// follow records the end of a started process, and deletes what containerd keeps of it. finish reads the rest of
// its output in between.
func (w *Workload) follow(ctx context.Context, task *running, finish func()) {
	task.await(task.exited)
	finish()

	if task.log != nil {
		task.log.Close() // The host reads what's left, whenever it asks.
	}

	if !w.isMain(task) {
		// Deleting the process closes its output, so this waits for what the
		// command left running and still prints. containerd has the ID until then.
		task.IO().Wait()
	}

	w.forget(ctx, task)
}

// report records the end of process 1, after its output, for who waits for it.
func (w *Workload) report(main *running, started time.Time) {
	w.mu.Lock()
	w.process = nil // Exec refuses commands from now on.
	w.mu.Unlock()

	end := workloads.GuestContainerExit{
		Reason: exitedReason, Code: main.code, Started: started, Finished: time.Time{},
	}
	if end.Code == nil { // It may still run, and hold its output open.
		end.Reason = lostReason
	} else {
		main.IO().Wait() // The output precedes the report. It ends with the container.
	}

	end.Finished = time.Now()

	w.mu.Lock()
	defer w.mu.Unlock()

	w.exit = end
	close(w.reported)
}
