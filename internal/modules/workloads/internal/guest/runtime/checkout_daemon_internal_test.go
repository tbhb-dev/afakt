// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package runtime

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/launch"
)

// stepper has the containers of a checkout in the made-up containerd. It runs
// their scripts with this computer's shell and Git, in the workload's workspace.
type stepper struct {
	*first // the container that the host creates

	workspace string
	// before is shell text that runs in front of a container's script, by the
	// container's name.
	before map[string]string

	mu    sync.Mutex
	open  []string             // containers of the checkout that aren't deleted
	made  []string             // and each one that was made
	specs map[string]*oci.Spec // by name
}

// deletes is a container of a checkout, which can be deleted.
type deletes struct {
	client.Container

	daemon *stepper
	name   string
}

var errNoSpec = errors.New("the container has no spec")

// container makes a container of a checkout, with its process.
func (s *stepper) container(
	ctx context.Context, name string, opts []client.NewContainerOpts,
) (box, error) {
	var (
		meta    containers.Container
		none    box
		request launch.Request
	)

	for _, opt := range opts {
		err := opt(namespaces.WithNamespace(ctx, namespace), nil, &meta)
		if err != nil {
			return none, errors.Join(err)
		}
	}

	spec := new(oci.Spec)

	err := json.Unmarshal(meta.Spec.GetValue(), spec)
	if err == nil && spec.Process == nil {
		err = errNoSpec
	}

	if err == nil {
		err = json.Unmarshal([]byte(spec.Process.Args[1]), &request)
	}

	if err != nil {
		return none, errors.Join(err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.open, s.made, s.specs[name] = append(s.open, name), append(s.made, name), spec

	// The command is: /bin/sh -c SCRIPT sh /workspace FORMAT COMMIT.
	process := new(first)
	process.exited, process.namespace = make(chan struct{}), true
	process.records, process.fails = new(sync.Map), new(sync.Map)

	process.env = append(slices.Clone(spec.Process.Env),
		"SCRIPT="+s.before[name]+request.Command[2], "FOLDER="+s.workspace,
		"FORMAT="+request.Command[5], "COMMIT="+request.Command[6])
	process.program = `set -- "$FOLDER" "$FORMAT" "$COMMIT"; eval "$SCRIPT"`

	return box{deletes{nil, s, name}, process}, nil
}

func (d deletes) Delete(context.Context, ...client.DeleteOpts) error {
	d.daemon.mu.Lock()
	defer d.daemon.mu.Unlock()

	d.daemon.open = slices.DeleteFunc(
		d.daemon.open,
		func(name string) bool { return name == d.name },
	)

	return nil
}

// newStepper adds the containers of a checkout to a workload on a made-up
// containerd, and gives it an empty workspace.
func newStepper(t *testing.T, subject *Workload, daemon *first) *stepper {
	t.Helper()

	steps := new(stepper)
	steps.first, steps.workspace = daemon, t.TempDir()
	steps.before, steps.specs = map[string]string{}, map[string]*oci.Spec{}
	daemon.other = steps.container
	subject.Workspace, subject.Logs = steps.workspace, t.TempDir()

	return steps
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

	command := exec.CommandContext(
		t.Context(),
		"git",
		"-c",
		"user.name=a",
		"-c",
		"user.email=a@b.c",
	)

	command.Args = append(command.Args, args...)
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
		os.WriteFile(folder+"/run", []byte("#!/bin/sh\n"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	git(t, folder, "add", "-A")
	git(t, folder, "update-index", "--chmod=+x", "run")
	git(t, folder, "commit", "-qm", "a")
	git(t, folder, "update-ref", "refs/heads/copy", "HEAD")

	return bundled(t, folder, format)
}

// bundled is the bundle of the branch copy of the repository in folder.
func bundled(t *testing.T, folder, format string) repository {
	t.Helper()

	out := t.TempDir()
	git(t, folder, "bundle", "create", "-q", out+"/bundle", "refs/heads/copy")

	return repository{format, git(t, folder, "rev-parse", "HEAD"), read(t, out, "bundle")}
}

// read is the content of the file name in folder.
func read(t *testing.T, folder, name string) []byte {
	t.Helper()

	data, err := fs.ReadFile(os.DirFS(folder), name)
	if err != nil {
		t.Fatal(err)
	}

	return data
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
	steps := newStepper(t, subject, daemon)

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
