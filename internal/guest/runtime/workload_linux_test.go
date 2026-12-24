// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
)

// first is a made-up containerd, and the process 1 of its one container, which
// ends on KILL or when a test says so.
type first struct {
	client.Task

	spec    string
	exited  chan client.ExitStatus
	signals []syscall.Signal
}

type box struct {
	client.Container

	process *first
}

//nolint:ireturn // The client's interface.
func (f *first) NewContainer(
	ctx context.Context, _ string, opts ...client.NewContainerOpts,
) (client.Container, error) {
	var meta containers.Container

	for _, opt := range opts {
		err := opt(namespaces.WithNamespace(ctx, namespace), nil, &meta)
		if err != nil {
			return nil, err
		}
	}

	f.spec = string(meta.Spec.GetValue())

	return box{nil, f}, nil
}

//nolint:ireturn // The client's interface.
func (b box) NewTask(context.Context, cio.Creator, ...client.NewTaskOpts) (client.Task, error) {
	return b.process, nil
}

func (f *first) Wait(context.Context) (<-chan client.ExitStatus, error) { return f.exited, nil }

func (*first) Start(context.Context) error { return nil }

//nolint:ireturn // The client's interface.
func (*first) IO() cio.IO {
	io, _ := cio.NullIO("")

	return io
}

func (f *first) Kill(_ context.Context, signal syscall.Signal, _ ...client.KillOpts) error {
	f.signals = append(f.signals, signal)
	if signal == syscall.SIGKILL {
		f.exit(137)
	}

	return nil
}

func (f *first) exit(code uint32) { f.exited <- *client.NewExitStatus(code, time.Time{}, nil) }

const (
	command = `{"name":"main","disk":"image","user":"run","hold":false,"tty":false,"stdin":false,
		"args":["make"],"working_dir":"/src","image_env":["HOME=/image"],"env":["A=spec"],
		"security":{"main":{"landlock":"launch"},"exec":{"landlock":"none"}}}`
	held = `{"name":"main","disk":"image","user":"0","hold":true,"tty":false,"stdin":false,
		"security":{"exec":{"landlock":"wide"}}}`
)

// workload is one on a made-up containerd, and where its end is reported.
func workload(t *testing.T) (*Workload, *first, chan guestv1.ContainerExitedParams) {
	t.Helper()

	//nolint:exhaustruct_v5 // Nothing has happened yet.
	daemon := &first{exited: make(chan client.ExitStatus, 1)}
	ended := make(chan guestv1.ContainerExitedParams, 1)

	root := t.TempDir()
	run := []byte("run:x:1000:1000::/home/run:/bin/sh\n")

	err := errors.Join(os.Mkdir(root+"/etc", 0o700), os.WriteFile(root+"/etc/passwd", run, private))
	if err != nil {
		t.Fatal(err)
	}

	//nolint:exhaustruct_v5 // The rest is the workload's own state.
	return &Workload{
		Daemon: daemon, Root: root, Prepare: func(string) error { return nil },
		Exited: func(params guestv1.ContainerExitedParams) { ended <- params },
	}, daemon, ended
}

// call makes one call, and returns its result and its error as text.
//
//nolint:ireturn // The caller's own type.
func call[P, R any](
	t *testing.T, function func(context.Context, P) (R, error), params string,
) (R, string) {
	t.Helper()

	var request P

	err := json.Unmarshal([]byte(params), &request)
	result, failed := function(t.Context(), request)

	return result, fmt.Sprint(errors.Join(err, failed))
}

func TestContainer(t *testing.T) {
	t.Parallel()

	subject, daemon, ended := workload(t)
	_, early := call(t, subject.ContainerStart, `{"name":"main"}`)
	got := []string{early} //nolint:prealloc // It grows as the calls are made.

	for _, params := range []string{
		strings.Replace(command, `"run"`, `"nobody"`, 1),
		strings.Replace(command, `"tty":false`, `"tty":true`, 1),
		strings.Replace(command, `"stdin":false`, `"stdin":true`, 1),
		command, command, held,
	} {
		_, refusal := call(t, subject.ContainerCreate, params)
		got = append(got, refusal)
	}

	for _, part := range []string{
		`/.afakt/bin/afakt-launch","{\"dir\":\"/src\",\"command\":[\"make\"],\"landlock\"`,
		`\"rules\":\"launch\",\"home\":\"/home/run\"`, `"A=spec"`, `"HOME=/home/run"`,
		`"user":{"uid":1000,`, `"capabilities":{}`,
	} {
		if !strings.Contains(daemon.spec, part) {
			t.Error("the spec lacks", part, daemon.spec)
		}
	}

	_, unsupported := call(t, subject.ContainerStart, `{"name":"main","tty_size":{}}`)
	started, failed := call(t, subject.ContainerStart, `{"name":"main","task_id":"one"}`)

	daemon.exit(127) // A missing program.

	exit := <-ended
	again, repeated := call(t, subject.ContainerStart, `{"name":"main","task_id":"one"}`)
	_, changed := call(t, subject.ContainerStart, `{"name":"main"}`)
	got = append(got, unsupported, failed, repeated, changed)

	if !slices.Equal(got, []string{
		"no_such_container", "unknown_user", "streams_unsupported", "streams_unsupported",
		"<nil>", "<nil>", "container_exists", //nolint:goconst // What each call returned.
		"streams_unsupported", "<nil>", "<nil>", "container_started",
	}) || !started.Started || again.Started || exit.Code == nil || *exit.Code != 127 {
		t.Fatal(got, started, again, exit)
	}
}

func TestHeldContainerStops(t *testing.T) {
	t.Parallel()

	const grace = 50 * time.Millisecond

	subject, daemon, ended := workload(t)
	_, created := call(t, subject.ContainerCreate, held)
	_, started := call(t, subject.ContainerStart, `{"name":"main"}`)
	begun := time.Now()

	subject.Stop(t.Context(), grace)

	exit := <-ended
	_, create := call(t, subject.ContainerCreate, held)
	_, start := call(t, subject.ContainerStart, `{"name":"main"}`)

	if !strings.Contains(daemon.spec, `["/.afakt/bin/catatonit","-P"]`) ||
		!strings.Contains(daemon.spec, `"user":{"uid":1000,"gid":1000,`) ||
		!slices.Equal(daemon.signals, []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL}) ||
		!slices.Equal([]string{created, started, create, start},
			[]string{"<nil>", "<nil>", "shutting_down", "shutting_down"}) ||
		time.Since(begun) < grace || exit.Code == nil || *exit.Code != 137 {
		t.Fatal(daemon.spec, daemon.signals, created, started, create, start, exit)
	}
}
