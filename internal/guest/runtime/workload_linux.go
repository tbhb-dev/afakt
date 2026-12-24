// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"strconv"
	"sync"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/launch"
)

// catatonit is process 1 of a container that's held open without a command.
const catatonit = "/.afakt/bin/catatonit"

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

	mu        sync.Mutex // one call at a time; guards everything below
	prepared  bool
	stopped   bool
	create    guestv1.ContainerCreateParams // the request that made container
	container client.Container
	start     guestv1.ContainerStartParams // the request that started process
	process   client.Task                  // process 1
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
	// Process 1 takes no input yet.
	case params.Tty || params.Stdin:
		return result, refused(guestv1.ErrorCodeInvalidParams, "streams_unsupported")
	}

	if !w.prepared {
		err := w.Prepare(params.Disk)
		if err != nil {
			return result, err
		}

		w.prepared = true
	}

	account := oci.WithUser(params.User)
	if params.Hold { // catatonit is no command of the image's user.
		account = oci.WithUIDGID(user, user)
	}

	spec := append(
		containerSpec(w.Root, false),
		oci.WithEnv(value(params.ImageEnv)), account, mainProcess(params),
	)

	container, err := w.Daemon.NewContainer(ctx, params.Name, client.WithNewSpec(spec...))
	if errors.Is(err, oci.ErrNoUsersFound) || errors.Is(err, oci.ErrNoGroupsFound) {
		return result, refused(guestv1.ErrorCodeInvalidParams, "unknown_user")
	}

	if err != nil {
		return result, fmt.Errorf("create the container: %w", err)
	}

	w.container, w.create = container, params

	return result, nil
}

// mainProcess sets what runs as process 1, without capabilities: catatonit, or
// the launcher, which becomes the command. It also adds afakt's variables, and
// the workload's after them, which override all others.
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
				Landlock: landlock(params.Security.Main, home),
			})
			if err != nil {
				return fmt.Errorf("describe the command: %w", err)
			}

			process.Args = []string{launcher, string(argument)}
		}

		process.Cwd, process.NoNewPrivileges = "/", true
		process.Capabilities = new(specs.LinuxCapabilities)
		host, _ := os.Hostname()
		env := append([]string{"HOSTNAME=" + host, "HOME=" + home}, value(params.Env)...)

		return oci.WithEnv(env)(ctx, caller, meta, spec)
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
	case w.process != nil && reflect.DeepEqual(w.start, params):
		return result, nil
	case w.process != nil:
		return result, refused(guestv1.ErrorCodeFailedPrecondition, "container_started")
	case params.TtySize != nil:
		return result, refused(guestv1.ErrorCodeInvalidParams, "streams_unsupported")
	}

	//nolint:exhaustruct_v5 // The rest is set later.
	main, creator := &running{ended: make(chan struct{})}, cio.Creator(cio.NullIO)

	if params.Tunnel != nil {
		var err error

		creator, err = main.record(w.Logs, value(params.TaskId), nil)
		if err != nil {
			return result, err
		}
	}

	process, exited, err := startTask(ctx, w.container, creator)
	if err != nil {
		main.discard()

		return result, fmt.Errorf("start process 1: %w", err)
	}

	w.start, w.process, main.Process = params, process, process

	go w.follow(main, exited, params, guestv1.ContainerExitedParams{
		Name: params.Name, RequestId: hostconn.RequestID(ctx), Reason: guestv1.ExitReasonExited,
		Code: nil, StartedAtMs: new(int(time.Now().UnixMilli())), FinishedAtMs: 0,
	})

	return guestv1.ContainerStartResult{Started: true}, nil
}

// Stop makes all later calls fail. It ends no process: StopContainers does.
func (w *Workload) Stop(context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.stopped = true

	return nil
}

// follow serves the streams of process 1, and reports its end.
func (w *Workload) follow(
	main *running, exited <-chan client.ExitStatus,
	params guestv1.ContainerStartParams, end guestv1.ContainerExitedParams,
) {
	var served sync.WaitGroup

	if params.Tunnel != nil {
		served.Go(func() {
			task := &hostconn.Task{Process: main, Output: main.output}

			err := w.Serve(*params.TaskId, *params.Tunnel, task)
			if err != nil {
				slog.Warn("the streams of process 1 ended early", "error", err)
			}
		})
	}

	main.await(exited)

	end.Code = main.code
	if end.Code == nil { // It may still run, and hold its output open.
		end.Reason = guestv1.ExitReasonLost
	} else {
		main.IO().Wait() // The output precedes the report. It ends with the container.
	}

	end.FinishedAtMs = int(time.Now().UnixMilli())
	w.Exited(end)

	if main.log != nil {
		main.log.Close() // The exit code in the stream follows the report.
	}

	served.Wait()
	main.discard()
}

//nolint:ireturn // The field's own type.
func value[T any](field *T) T {
	return *cmp.Or(field, new(T))
}
