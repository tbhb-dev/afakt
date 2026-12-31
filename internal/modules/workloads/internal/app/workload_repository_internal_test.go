// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	badBundle  = "unreadable bundle"
	sha1Format = "sha1"
)

type copyTestGuest struct {
	Guest

	start func(context.Context, workloads.Command, io.Writer, io.Writer) (Process, error)
}

//nolint:ireturn // A fake guest has to match the interface of a real one.
func (g copyTestGuest) Start(
	ctx context.Context,
	cmd workloads.Command,
	out, stderr io.Writer,
) (Process, error) {
	return g.start(ctx, cmd, out, stderr)
}

type copyTestProcess struct {
	Process

	done   <-chan struct{}
	blocks bool
	delay  time.Duration // How long a signal takes.
	closed atomic.Bool
	killed atomic.Bool // While its stream was still open.
}

func (p *copyTestProcess) Stdin() io.WriteCloser { return p }

func (p *copyTestProcess) Write(data []byte) (int, error) {
	if p.blocks {
		<-p.done

		return 0, io.ErrClosedPipe
	}

	return len(data), nil
}

func (p *copyTestProcess) Close() error {
	p.closed.Store(true)

	return nil
}

// Signal fails, as if the kill never reached the shell.
func (p *copyTestProcess) Signal(sig workloads.Signal) error {
	select {
	case <-p.done:
	default:
		p.killed.Store(sig == workloads.Kill)
	}

	time.Sleep(p.delay)

	return workloads.ErrUnsupported
}

func (p *copyTestProcess) Wait() (workloads.Exit, error) {
	<-p.done

	return workloads.Exit{}, context.Canceled
}

// lateReader is a bundle that can't be read after this time.
type lateReader time.Duration

func (r lateReader) Read([]byte) (int, error) {
	time.Sleep(time.Duration(r))

	return 0, io.ErrUnexpectedEOF
}

func TestSendRepositoryLimit(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"start", "input", "wait", stepCancel, badBundle, "late"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { checkCopyLimit(t, mode) })
		})
	}
}

func checkCopyLimit(t *testing.T, mode string) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	proc := new(copyTestProcess)
	proc.blocks = mode == "input"

	guest := copyTestGuest{
		Guest: nil,
		start: func(ctx context.Context, _ workloads.Command, _, _ io.Writer) (Process, error) {
			if mode == "start" {
				<-ctx.Done()

				return nil, errors.Join(ctx.Err())
			}

			proc.done = ctx.Done()

			return proc, nil
		},
	}

	var input io.Reader = strings.NewReader("bundle")

	wantErr, wantTime := context.DeadlineExceeded, repositoryLimit

	switch mode {
	case stepCancel:
		timer := time.AfterFunc(time.Second, cancel)
		defer timer.Stop()

		wantErr, wantTime = context.Canceled, time.Second
	case badBundle:
		input = io.MultiReader(input, iotest.ErrReader(io.ErrUnexpectedEOF))
		wantErr, wantTime = io.ErrUnexpectedEOF, 0
	case "late":
		proc.delay = time.Second
		input, wantErr = lateReader(repositoryLimit-time.Millisecond), io.ErrUnexpectedEOF
	}

	start := time.Now()
	err := sendRepository(ctx, guest, testBundle(0), input)
	elapsed := time.Since(start)
	closed, killed := proc.closed.Load(), proc.killed.Load()

	time.Sleep(proc.delay) // The copy doesn't wait for a slow signal, but the test has to.

	// Only a whole bundle ends the shell's input, and only an unreadable one its life.
	if !errors.Is(err, wantErr) || elapsed != wantTime ||
		killed != errors.Is(wantErr, io.ErrUnexpectedEOF) ||
		closed != (mode == "wait" || mode == stepCancel) {
		t.Fatalf("copy returned %v after %s, ended the input: %t, killed the shell: %t",
			err, elapsed, closed, killed)
	}
}

func TestRepositoryTail(t *testing.T) {
	t.Parallel()

	tail := new(repositoryTail)
	_, _ = io.WriteString(tail, strings.Repeat("x", 1<<20))
	_, _ = io.WriteString(tail, "\x1b[31m\u202e\nreason\n")

	quoted := tail.quoted()

	if !strings.HasSuffix(quoted, `\x1b[31m\u202e\nreason"`) ||
		len(quoted) > repositoryErrorSize+16 {
		t.Fatalf("unsafe or excessive guest diagnostic: %q", quoted)
	}
}

const (
	stepBundle, stepStderr, stepLaunch = "bundle", "stderr", "launch"
	stepCopy, stepCancel               = "copy", "cancel"
	bundleData                         = "the bundle's data"
	killFilesLeft, killOther           = "files-left", "other"
	repoFolder                         = "/repo"
)

var (
	errRepoStep   = errors.New("step failed")
	errRepoLocked = errors.New("still locked")
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errRepoStep }

// closing counts how often a bundle was closed.
type closing struct {
	io.Reader

	closed int
}

func (c *closing) Close() error {
	c.closed++

	return nil
}

// unpacking is a shell that reads the bundle to its end and exits with status 0.
type unpacking struct {
	Process

	got   bytes.Buffer
	ended chan struct{}
}

func (p *unpacking) Stdin() io.WriteCloser { return p }

func (p *unpacking) Write(data []byte) (int, error) {
	count, err := p.got.Write(data)

	return count, errors.Join(err)
}

func (p *unpacking) Close() error {
	close(p.ended)

	return nil
}

func (p *unpacking) Wait() (workloads.Exit, error) {
	<-p.ended

	return workloads.Exit{Code: 0}, nil
}

type killGuest struct {
	copyTestGuest

	killed atomic.Bool
	alive  bool
	err    error
}

func (g *killGuest) Kill(ctx context.Context) error {
	g.killed.Store(true)
	g.alive = ctx.Err() == nil

	return g.err
}

// repoCase is a computer with a repository, whose new workload gets a copy of it.
type repoCase struct {
	*starter

	killMode string
	subCount int
	stderr   bytes.Buffer
	bundle   *closing
	shell    *unpacking
	killing  killGuest
	cancel   context.CancelFunc // Of the caller, not of its terminal.
}

func killErrFor(mode string) error {
	return map[string]error{killFilesLeft: workloads.ErrFilesLeft, killOther: errRepoLocked}[mode]
}

// testBundle describes a bundle that leaves out this many submodules.
func testBundle(subCount int) workloads.BundleInfo {
	subs := make([]string, subCount)
	for i := range subs {
		subs[i] = "sub\x1b[31m" + string(rune('a'+i))
	}

	return workloads.BundleInfo{
		Size: 50_900_000, Source: "abc123", Commit: "def456", Format: sha1Format, Submodules: subs,
	}
}

func (tc *repoCase) Bundle(
	_ context.Context, folder, commit string,
) (workloads.BundleInfo, io.ReadCloser, error) {
	err := tc.pass(stepBundle)
	if err != nil || folder != repoFolder || commit != "" {
		return testBundle(0), nil, errRepoStep
	}

	tc.bundle = &closing{Reader: strings.NewReader(bundleData), closed: 0}

	return testBundle(tc.subCount), tc.bundle, nil
}

// started is the guest's part of the copy.
func (tc *repoCase) started(ctx context.Context, cmd workloads.Command) error {
	tc.steps = append(tc.steps, stepCopy)

	if !slices.Equal(cmd.Args[3:], []string{"sh", "/workspace", sha1Format, "def456"}) {
		return errRepoLocked
	}

	switch tc.fails {
	case stepCancel:
		tc.cancel()

		return errors.Join(ctx.Err())
	case stepHangup:
		tc.booting()

		return errors.Join(ctx.Err())
	case stepCopy:
		return errRepoStep
	default:
		return nil
	}
}

func TestCreateRepository(t *testing.T) {
	t.Parallel()

	rapid.Check(t, checkCreateRepository)

	for sz, want := range map[int64]string{0: "0 B", 5120: "5.1 KB", 50_900_000: "50.9 MB", 1_200_000_000: "1.2 GB"} {
		if got := bundleSize(sz); got != want {
			t.Fatalf("bundleSize(%d) = %q, want %q", sz, got, want)
		}
	}
}

// Safety: nothing boots unless the bundle exists and the message is out. A failed or
// canceled copy deletes the workload, also after the terminal closed, and every way out
// closes the bundle. Liveness: a create returns once its shell has.
func checkCreateRepository(run *rapid.T) {
	all := []string{"", stepBundle, stepStderr, stepLaunch, stepCopy, stepCancel, stepHangup}
	fix := new(repoCase)
	fix.starter = newStarter(rapid.SampledFrom(all).Draw(run, "fails"))
	fix.shell = new(unpacking)
	fix.shell.ended = make(chan struct{})
	fix.subCount = rapid.SampledFrom([]int{0, 1, 12}).Draw(run, "subs")
	fix.killMode = rapid.SampledFrom([]string{"ok", killFilesLeft, killOther}).Draw(run, "kill")
	fix.killing.err = killErrFor(fix.killMode)
	fix.killing.start = func(
		ctx context.Context, cmd workloads.Command, _, _ io.Writer,
	) (Process, error) {
		return fix.shell, fix.started(ctx, cmd)
	}
	fix.guest = &fix.killing

	ctx, cancel := context.WithCancel(run.Context())
	defer cancel()

	fix.cancel = cancel

	var out io.Writer = &fix.stderr
	if fix.fails == stepStderr {
		out = failingWriter{}
	}

	var opts workloads.LocalOptions

	opts.Repository = repoFolder
	service := fix.service()
	service.Repository = fix

	gotID, err := service.Create(ctx, opts, nil, out)

	if fix.bundle != nil && fix.bundle.closed != 1 {
		run.Fatalf("%s: the bundle was closed %d times", fix.fails, fix.bundle.closed)
	}

	checkCreateOutcome(run, fix, gotID, err)
}

func checkCreateOutcome(run *rapid.T, fix *repoCase, gotID string, err error) {
	run.Helper()

	if fix.fails == "" {
		want := []string{stepBundle, stepLaunch, stepCopy} // After the preparation.
		ran := slices.Equal(fix.steps[max(0, len(fix.steps)-len(want)):], want) &&
			fix.shell.got.String() == bundleData

		if err != nil || !ran || fix.killing.killed.Load() ||
			gotID != fix.instance.Spec.Labels[workloadLabel] {
			run.Fatalf("success: id=%q err=%v steps=%v", gotID, err, fix.steps)
		}

		checkRepositoryMessage(run, fix.stderr.String(), fix.subCount)

		return
	}

	checkCreateFailure(run, fix, gotID, err)
}

func checkCreateFailure(run *rapid.T, fix *repoCase, gotID string, err error) {
	run.Helper()

	killed := fix.killing.killed.Load()
	wantKill := slices.Contains([]string{stepCopy, stepCancel, stepHangup}, fix.fails)

	if err == nil || gotID != "" || killed != wantKill {
		run.Fatalf("%s: id=%q err=%v killed=%t", fix.fails, gotID, err, killed)
	}

	earlyStop := fix.fails == stepBundle || fix.fails == stepStderr
	if earlyStop && (fix.steps[len(fix.steps)-1] != stepBundle || fix.stderr.Len() != 0) {
		run.Fatalf("%s wrote %q or ran %v", fix.fails, fix.stderr.String(), fix.steps)
	}

	if wantKill {
		checkKillError(run, fix, err)
	}
}

func checkKillError(run *rapid.T, fix *repoCase, err error) {
	run.Helper()

	if !fix.killing.alive {
		run.Fatalf("%s: kill got canceled context", fix.fails)
	}

	workloadID := fix.instance.Spec.Labels[workloadLabel]
	wantErr, hint := killErrFor(fix.killMode), "'afakt workload delete --local "+workloadID+"'"

	if wantErr != nil && (!strings.Contains(err.Error(), hint) || !errors.Is(err, wantErr)) {
		run.Fatalf("%s/%s: unexpected error %v", fix.fails, fix.killMode, err)
	}
}

func checkRepositoryMessage(run *rapid.T, msg string, subCount int) {
	run.Helper()

	want := "Copying commit abc123 (50.9 MB) with its history, " +
		"so earlier commits and their authors go too.\n" +
		"Everything else in the repository stays on this computer.\n"
	if !strings.HasPrefix(msg, want) || strings.Contains(msg, "\x1b") {
		run.Fatalf("unexpected message: %q", msg)
	}

	rest := strings.TrimPrefix(msg, want)
	expected, ok := map[int]string{0: "", 1: "Left out: 1 submodule (\"sub\\x1b[31ma\").\n"}[subCount]

	if ok && rest != expected {
		run.Fatalf("subCount %d: %q", subCount, rest)
	} else if !ok && (!strings.HasPrefix(rest, "Left out: 12 submodules (") ||
		!strings.HasSuffix(rest, ", and 2 more).\n") || strings.Count(rest, "sub\\x1b[31m") != 10) {
		run.Fatalf("many submodules line: %q", rest)
	}
}
