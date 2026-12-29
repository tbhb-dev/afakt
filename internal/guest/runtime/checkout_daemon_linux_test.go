// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/launch"
)

// stepper is the made-up containerd with the containers of a checkout too. It
// runs their scripts with this computer's shell and Git, in the workload's
// workspace.
type stepper struct {
	*first

	workspace string
	// before is shell text that runs in front of a container's script, by the
	// container's name.
	before map[string]string

	mu    sync.Mutex
	open  []string             // containers of the checkout that aren't deleted
	made  []string             // and each one that was made
	specs map[string]*oci.Spec // by name
}

var errNoSpec = errors.New("the container has no spec")

type stepBox struct {
	client.Container

	daemon *stepper
	name   string
}

//nolint:ireturn // The client's interface.
func (s *stepper) NewContainer(
	ctx context.Context, name string, opts ...client.NewContainerOpts,
) (client.Container, error) {
	if name != copyContainer && name != verifyContainer {
		return s.first.NewContainer(ctx, name, opts...)
	}

	var meta containers.Container

	for _, opt := range opts {
		err := opt(namespaces.WithNamespace(ctx, namespace), nil, &meta)
		if err != nil {
			return nil, err
		}
	}

	spec := new(oci.Spec)

	err := errors.Join(json.Unmarshal(meta.Spec.GetValue(), spec))

	s.mu.Lock()
	defer s.mu.Unlock()

	s.open, s.made, s.specs[name] = append(s.open, name), append(s.made, name), spec

	return &stepBox{nil, s, name}, err
}

//nolint:ireturn // The client's interface.
func (b *stepBox) NewTask(
	_ context.Context, create cio.Creator, _ ...client.NewTaskOpts,
) (client.Task, error) {
	b.daemon.mu.Lock()
	spec := b.daemon.specs[b.name]
	b.daemon.mu.Unlock()

	var request launch.Request

	if spec == nil || spec.Process == nil {
		return nil, errNoSpec
	}

	err := errors.Join(json.Unmarshal([]byte(spec.Process.Args[1]), &request))
	if err != nil {
		return nil, err
	}

	// The command is: /bin/sh -c SCRIPT sh /workspace FORMAT COMMIT.
	env := append(slices.Clone(spec.Process.Env),
		"SCRIPT="+b.daemon.before[b.name]+request.Command[2], "FOLDER="+b.daemon.workspace,
		"FORMAT="+request.Command[5], "COMMIT="+request.Command[6])
	//nolint:exhaustruct_v5 // Nothing has happened yet.
	process := &first{
		exited: make(chan struct{}), records: new(sync.Map), fails: new(sync.Map),
		env: env, namespace: true,
		program: `set -- "$FOLDER" "$FORMAT" "$COMMIT"; eval "$SCRIPT"`,
	}

	process.pipes, err = create(b.name)
	process.records.Store(process, b.name)

	return process, err
}

func (b *stepBox) Delete(context.Context, ...client.DeleteOpts) error {
	b.daemon.mu.Lock()
	defer b.daemon.mu.Unlock()

	b.daemon.open = slices.DeleteFunc(
		b.daemon.open,
		func(name string) bool { return name == b.name },
	)

	return nil
}

// containers returns the containers of a checkout that aren't deleted, and all
// that were made.
func (s *stepper) containers() ([]string, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.open), slices.Clone(s.made)
}

// repository is a bundle of one commit, as the host makes it.
type repository struct {
	format, commit string
	bundle         []byte
}

func git(t *testing.T, folder string, args ...string) string {
	t.Helper()

	//nolint:gosec // The test's own arguments.
	command := exec.CommandContext(t.Context(), "git", append([]string{
		"-c", "user.name=a", "-c", "user.email=a@example.com",
	}, args...)...)

	command.Dir = folder

	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")

	out, err := command.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}

	return strings.TrimSpace(string(out))
}

// source is a repository with a file, a folder, a symbolic link and an
// executable file.
func source(t *testing.T, format string) repository {
	t.Helper()

	folder := t.TempDir()
	git(t, folder, "init", "-q", "--template=", "--object-format="+format, ".")

	err := errors.Join(
		os.WriteFile(folder+"/file", []byte("text\n"), 0o600),
		os.Mkdir(folder+"/folder", 0o700),
		os.WriteFile(folder+"/folder/inner", []byte("inner\n"), 0o600),
		os.Symlink("file", folder+"/link"),
		os.WriteFile(folder+"/run", []byte("#!/bin/sh\n"), 0o700), //nolint:gosec // A program.
	)
	if err != nil {
		t.Fatal(err)
	}

	git(t, folder, "add", "-A")
	git(t, folder, "commit", "-qm", "a")
	git(t, folder, "update-ref", "refs/heads/copy", "HEAD")

	out := filepath.Join(t.TempDir(), "bundle")
	git(t, folder, "bundle", "create", "-q", out, "refs/heads/copy")

	data, err := os.ReadFile(out) //nolint:gosec // Made just now.
	if err != nil {
		t.Fatal(err)
	}

	return repository{format, git(t, folder, "rev-parse", "HEAD"), data}
}

// params are those of a checkout of the repository.
func (r repository) params() guestv1.WorkspaceCheckoutParams {
	return guestv1.WorkspaceCheckoutParams{
		UnderscoreMeta: nil, Id: "co", Format: guestv1.ObjectFormat(r.format),
		Commit: r.commit, Size: len(r.bundle),
		Tunnel: guestv1.ExecTunnel{Id: "out", InputId: "in", Offset: nil},
	}
}

// The reasons that a checkout and a start after it give.
const (
	failedReason    = "checkout_failed"
	startBlocked    = "checkout_blocked"
	exists          = "checkout_exists"
	tooShort        = "bundle_too_short"
	refusedShutdown = "shutting_down"
	noContainer     = "no_such_container"
	outOfTime       = "deadline_exceeded"
	wasCanceled     = "canceled"
)

// ending is how the input of a checkout ends.
type ending int

const (
	sentEnd    ending = iota // with the message that says so
	streamLost               // with the stream alone
	stillOpen                // not at all
)

// taken is what the host got of a checkout's task.
type taken struct {
	output string
	code   *int
}

type serveFunc = func(string, guestv1.ExecTunnel, *hostconn.Task) error

// feeds serves a checkout's task as the guest's streams do: data as its input,
// which then ends as how says. The result goes to got, if it isn't nil.
func feeds(data []byte, how ending, got chan<- taken) serveFunc {
	return func(_ string, _ guestv1.ExecTunnel, task *hostconn.Task) error {
		watcher, _ := task.Process.(interface{ InputEnded() })
		written := make(chan struct{})

		go func() {
			defer close(written)

			feed(task.Process, watcher, data, how)
		}()

		var output strings.Builder

		for buffer := make([]byte, 1024); ; {
			_, count, err := task.Output.Read(context.Background(), buffer)
			output.Write(buffer[:count])

			if err != nil {
				break
			}
		}

		task.Output.Close()

		code, err := task.Process.ExitCode(context.Background())

		<-written

		_ = task.Process.Resize(context.Background(), 1, 1) // It has no effect.

		if got != nil {
			got <- taken{output.String(), code}
		}

		return err
	}
}

// feed sends data to a checkout in pieces, and ends the input as how says.
func feed(
	process hostconn.Process, watcher interface{ InputEnded() }, data []byte, how ending,
) {
	const piece = 32 << 10

	var err error
	for rest := data; len(rest) > 0 && err == nil; rest = rest[min(len(rest), piece):] {
		_, err = process.Write(rest[:min(len(rest), piece)])
	}

	switch {
	case err == nil && how == sentEnd:
		_ = process.CloseWrite()
	case err != nil || how == streamLost:
		watcher.InputEnded()
	}
}

// fresh is a workload with a created container and an empty workspace.
func fresh(t *testing.T, create string) (*Workload, *stepper) {
	t.Helper()

	subject, daemon, _ := workload(t)
	//nolint:exhaustruct_v5 // Nothing has happened yet.
	steps := &stepper{
		first: daemon, workspace: t.TempDir(), before: map[string]string{},
		specs: map[string]*oci.Spec{},
	}
	subject.Daemon, subject.Workspace, subject.Logs = steps, steps.workspace, t.TempDir()

	_, created := call(t, subject.ContainerCreate, create)
	if created != worked {
		t.Fatal(created)
	}

	return subject, steps
}

// checked runs one checkout, and returns its result and its reason, or "".
func checked(
	t *testing.T, subject *Workload, params guestv1.WorkspaceCheckoutParams,
) (guestv1.WorkspaceCheckoutResult, string, string) {
	t.Helper()

	result, err := subject.WorkspaceCheckout(t.Context(), params)
	reason, text := failureOf(err)

	return result, reason, text
}

func failureOf(err error) (string, string) {
	if err == nil {
		return "", ""
	}

	var failed *hostconn.CallError
	if !errors.As(err, &failed) {
		return "no call error: " + err.Error(), ""
	}

	return failed.Reason, failed.Error()
}

// leftovers is what a checkout left that it mustn't.
func leftovers(t *testing.T, subject *Workload, daemon *stepper) string {
	t.Helper()

	logs, err := os.ReadDir(subject.Logs)
	_, bundle := os.Lstat(filepath.Join(subject.Workspace, bundleFile))
	open, _ := daemon.containers()

	if err != nil || len(logs) != 0 || !errors.Is(bundle, os.ErrNotExist) || len(open) != 0 {
		return fmt.Sprint("logs ", logs, err, ", bundle ", bundle, ", containers ", open)
	}

	return ""
}
