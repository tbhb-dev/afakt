// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	passwd "github.com/moby/sys/user"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/launch"
)

const (
	launcher = "/.afakt/bin/afakt-launch"
	// catatonit is process 1 of a container that's held open without a command.
	catatonit = "/.afakt/bin/catatonit"
)

// Daemon is what a workload needs of containerd's client.
type Daemon interface {
	NewContainer(
		ctx context.Context, id string, opts ...client.NewContainerOpts,
	) (client.Container, error)
}

// Workload is the one container of a workload, behind the host's calls. Set the
// exported fields before the first call.
type Workload struct {
	Daemon Daemon
	Root   string // where Prepare puts the image's files
	// Prepare mounts the image on the named disk at Root, and gives the
	// workspace to the run user.
	Prepare func(disk string) error
	// Exited is called once for each start, when process 1 has ended.
	Exited func(guestv1.ContainerExitedParams)
	// Logs is the folder for the output of running processes, on the scratch disk.
	Logs string
	// Serve serves a process's streams, and returns once both have ended.
	Serve func(taskID string, tunnel guestv1.ExecTunnel, task *hostconn.Task) error

	starts sync.WaitGroup // the starts that run; none begins once stopped is set

	mu        sync.Mutex // guards everything below, and no start holds it
	prepared  bool
	stopped   bool
	create    guestv1.ContainerCreateParams // the request that made container
	container client.Container
	start     guestv1.ContainerStartParams // the request that made main
	process   client.Task                  // process 1

	main *running // process 1 too, from its reservation on, also after its end
	// tasks has each process, from its reservation until containerd has deleted it.
	// Process 1 can be without an ID.
	tasks map[string]*running
}

func refused(code guestv1.ErrorCode, reason string) error {
	//nolint:err113 // The reason is all there is to say.
	return &hostconn.CallError{Code: code, Reason: reason, Err: errors.New(reason)}
}

// ContainerCreate creates the container, and starts nothing.
//
//nolint:cyclop // One case for each refusal.
func (w *Workload) ContainerCreate(
	ctx context.Context, params guestv1.ContainerCreateParams,
) (guestv1.ContainerCreateResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	params.UnderscoreMeta = nil // A repeat can have another time limit.
	result := guestv1.ContainerCreateResult{Applied: params.Security}

	switch {
	case w.stopped:
		return result, refused(guestv1.ErrorCodeUnavailable, "shutting_down")
	case w.container != nil && reflect.DeepEqual(w.create, params):
		return result, nil
	case w.container != nil:
		return result, refused(guestv1.ErrorCodeAlreadyExists, "container_exists")
	}

	if !w.prepared {
		err := w.Prepare(params.Disk)
		if err != nil {
			return result, err
		}

		w.prepared = true
	}

	err := writeCertificate(ownFolder, params.CaCertificate)
	if err != nil {
		return result, err
	}

	account := oci.WithUser(params.User)
	if params.Hold { // catatonit is no command of the image's user.
		account = oci.WithUIDGID(user, user)
	}

	spec := append(
		containerSpec(w.Root),
		oci.WithEnv(value(params.ImageEnv)), account, mainProcess(params),
	)

	container, err := w.Daemon.NewContainer(ctx, params.Name, client.WithNewSpec(spec...))
	if errors.Is(err, oci.ErrNoUsersFound) || errors.Is(err, oci.ErrNoGroupsFound) {
		return result, refused(guestv1.ErrorCodeInvalidParams, "unknown_user")
	}

	if err != nil {
		return result, fmt.Errorf("create the container: %w", err)
	}

	w.container, w.create, w.tasks = container, params, map[string]*running{}

	return result, nil
}

// mainProcess sets what runs as process 1, without capabilities: catatonit, or
// the launcher, which becomes the command. It also adds afakt's variables, and
// the workload's after them, which override all others. Exec's commands use it too.
func mainProcess(params guestv1.ContainerCreateParams) oci.SpecOpts {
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
			argument, err := json.Marshal(launch.Request{
				Dir: value(params.WorkingDir), Command: value(params.Args),
				Landlock: landlock(params.Security.Main, home), Terminal: params.Tty,
			})
			if err != nil {
				return fmt.Errorf("describe the command: %w", err)
			}

			process.Args = []string{launcher, string(argument)}
			if params.Tty {
				process.Terminal = true
			}
		}

		process.Cwd, process.NoNewPrivileges = "/", true
		process.Capabilities = new(specs.LinuxCapabilities)
		host, _ := os.Hostname()
		own := []string{"HOSTNAME=" + host, "HOME=" + home}
		process.Env = environment(process.Env, own, value(params.Env))

		return nil
	}
}

// landlock is the launcher's rules for a kind of task, or nil for none.
func landlock(security *guestv1.TaskSecurity, home string) *launch.Landlock {
	if security == nil || security.Landlock == guestv1.LandlockRulesNone {
		return nil
	}

	//nolint:exhaustruct_v5 // The guest has no other folders yet.
	return &launch.Landlock{
		Rules: string(security.Landlock), Home: home, WritePaths: []string{"/result"},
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

// ContainerStart starts process 1. A missing program is no error here: the
// container exits with 127. With a tunnel, Serve gets its streams.
//
//nolint:cyclop // One case for each refusal.
func (w *Workload) ContainerStart(
	ctx context.Context, params guestv1.ContainerStartParams,
) (guestv1.ContainerStartResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	var result guestv1.ContainerStartResult // of a refusal and of a repeat

	params.UnderscoreMeta = nil

	switch {
	case w.stopped:
		return result, refused(guestv1.ErrorCodeUnavailable, "shutting_down")
	case w.container == nil || params.Name != w.create.Name:
		return result, refused(guestv1.ErrorCodeNotFound, "no_such_container")
	case w.main != nil && reflect.DeepEqual(w.start, params):
		main := w.main

		w.mu.Unlock()
		defer w.mu.Lock()

		return result, main.settle(ctx)
	case w.main != nil:
		return result, refused(guestv1.ErrorCodeFailedPrecondition, "container_started")
	case (w.create.Tty || w.create.Stdin) && params.Tunnel == nil:
		return result, refused(guestv1.ErrorCodeInvalidParams, "tunnel_required")
	case params.TtySize != nil && !w.create.Tty:
		return result, refused(guestv1.ErrorCodeInvalidParams, "no_terminal")
	}

	//nolint:exhaustruct_v5 // The rest is set later.
	main := &running{id: value(params.TaskId), tunnel: params.Tunnel, terminal: w.create.Tty}

	creator, err := w.mainIO(ctx, main, params)
	if err != nil {
		return result, err
	}

	w.main, w.start = main, params

	process, err := w.launchMain(ctx, main, creator, params.TtySize)
	if err != nil {
		return result, err
	}

	w.process = process
	end := guestv1.ContainerExitedParams{
		Name: params.Name, RequestId: hostconn.RequestID(ctx), Reason: guestv1.ExitReasonExited,
		Code: nil, StartedAtMs: new(int(time.Now().UnixMilli())), FinishedAtMs: 0,
	}

	go w.follow(context.WithoutCancel(ctx), main, func() { w.report(main, end) })

	return guestv1.ContainerStartResult{Started: true}, nil
}

// Stop makes all later calls fail, and cancels the starts that run. It returns
// once each of them has a running process or none, or with ctx's error. If the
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

// mainIO prepares containerd's IO creator for process 1.
func (w *Workload) mainIO(
	ctx context.Context, main *running, params guestv1.ContainerStartParams,
) (cio.Creator, error) {
	if params.Tunnel == nil {
		return cio.NullIO, nil
	}

	var input io.Reader
	if w.create.Stdin {
		input = main.takeInput(ctx)
	}

	return main.record(w.Logs, value(params.TaskId), input)
}

// launchMain launches process 1. A repeated call gets the error too.
//
//nolint:ireturn // The client's interface.
func (w *Workload) launchMain(
	ctx context.Context, main *running, creator cio.Creator, size *guestv1.TtySize,
) (client.Task, error) {
	var process client.Task

	err := w.launch(ctx, main, func(ctx context.Context) error {
		var err error

		// Cut off, containerd would clean up beside the caller.
		process, err = w.container.NewTask(context.WithoutCancel(ctx), creator)
		if err == nil {
			main.Process = process
			err = begin(ctx, main, size)
		}

		if err != nil {
			return fmt.Errorf("start process 1: %w", err)
		}

		return nil
	})

	return process, err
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

// follow serves the streams of a started process, and forgets it once they and
// the process have ended. finish reads the rest of the output in between.
func (w *Workload) follow(ctx context.Context, task *running, finish func()) {
	var served sync.WaitGroup

	if task.tunnel != nil {
		served.Go(func() {
			streams := &hostconn.Task{Process: task, Output: task.output}

			err := w.Serve(task.id, *task.tunnel, streams)
			if err != nil {
				slog.Warn("the streams of a process ended early", "task", task.id, "error", err)
			}
		})
	}

	task.await(task.exited)
	finish()

	if task.log != nil {
		task.log.Close()
	}

	served.Wait()

	if !w.isMain(task) {
		_ = task.log.Remove()

		// Deleting the process closes its output, so this waits for what the
		// command left running and still prints. containerd has the ID until then.
		task.IO().Wait()
	}

	w.forget(ctx, task)
}

// report tells the host about the end of process 1, after its output.
func (w *Workload) report(main *running, end guestv1.ContainerExitedParams) {
	w.mu.Lock()
	w.process = nil // Exec refuses commands from now on.
	w.mu.Unlock()

	end.Code = main.code
	if end.Code == nil { // It may still run, and hold its output open.
		end.Reason = guestv1.ExitReasonLost
	} else {
		main.IO().Wait() // The output precedes the report. It ends with the container.
	}

	end.FinishedAtMs = int(time.Now().UnixMilli())
	w.Exited(end) // The exit code in the stream follows it.
}

//nolint:ireturn // The field's own type.
func value[T any](field *T) T {
	return *cmp.Or(field, new(T))
}
