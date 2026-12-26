// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitbundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/diskspace"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/program"
)

const (
	workloadLabel = "afakt.workload"
	answerWait    = time.Minute // How long exec and shell wait for a silent workload.

	// The supervisor stops a command that nothing waits for.
	stoppedWaiting = "stopped waiting, so the workload stops its command"
	termGrace      = 10 * time.Second

	imageAccount = "tbhb-agent" // Whose token reads the private image.
)

var (
	errBooting     = errors.New("still booting: wait for it to start, then run the command again")
	errModelSocket = errors.New(
		"the server's socket for model requests is missing, or not private to you. " +
			"Restart the server with the same AFAKT_STORAGE_ASSETS as this command. " +
			"If that doesn't help, the server's log has the reason",
	)
)

// Workloads manages local workloads across command invocations.
type Workloads struct {
	//exhaustruct:optional
	answerWait time.Duration // Set only by tests.
	// Telemetry records the calls of Create and Run. Nil records nothing.
	Telemetry *faults.Telemetry //exhaustruct:optional
}

// prepare makes the folders and the disks that a new workload needs.
func prepare(local vmprovider.Provider) error {
	err := local.CheckControlPath()
	if err != nil {
		return errors.Join(err)
	}

	for _, folder := range []string{local.Assets, local.State, local.Cache, local.Logs} {
		// An assets folder of the operator's own has no log folder beside it.
		if folder == "" {
			continue
		}

		// A folder that was already there may be open to others.
		err = host.New().MakePrivate(folder)
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(vmprovider.PrepareDisks(local.Assets))
}

func provider(ctx context.Context) (vmprovider.Provider, error) {
	var local vmprovider.Provider

	paths, err := config.LocalFolders(ctx, os.LookupEnv)
	if err != nil {
		return local, errors.Join(err)
	}

	local.Assets, local.State, local.Logs = paths.Assets, paths.State, paths.Logs
	local.Cache, local.Sockets, local.Link = paths.Cache, paths.Runtime, paths.Link

	// Only a person at a terminal sees progress: scripts see nothing new.
	if term.IsTerminal(int(os.Stderr.Fd())) {
		local.Progress = os.Stderr
	}

	local.PullImage = serverPull(local.Progress)

	return local, nil
}

// serverPull has the afakt server download the private image. It first says so on
// progress, if there is one. It reads the server's socket from the configuration only
// when it's called, so that no other image needs it.
func serverPull(progress io.Writer) func(context.Context, string) (string, error) {
	return func(ctx context.Context, reference string) (string, error) {
		if progress != nil {
			// A line that didn't arrive is no reason to stop.
			_, _ = fmt.Fprintln(progress, "The afakt server is downloading the image.")
		}

		// The empty version is never compared with the server's.
		client := serverapi.New("", func() (string, error) {
			// The port only matters to a server.
			cfg, err := config.LoadFlags(nil, os.LookupEnv, 0, io.Discard)

			return cfg.Server.Socket, err //nolint:wrapcheck // The client says what it's for.
		})

		return client.PullImage(ctx, reference)
	}
}

// checkLink refuses a link.sock that no server can have, before anything boots. The
// supervisor could only log it.
//
//nolint:forbidigo // A probe with a limit of 1 second, for a running server.
func checkLink(ctx context.Context, path string) error {
	if path == "" {
		return fmt.Errorf("an LLM profile needs an absolute AFAKT_STORAGE_ASSETS: %w",
			os.ErrInvalid)
	}

	err := config.CheckSocket(path)
	if err != nil {
		return fmt.Errorf("%w: set AFAKT_STORAGE_ASSETS to a shorter absolute path, "+
			"or use a shorter HOME", err)
	}

	err = host.New().CheckOwnedDir(filepath.Dir(path))
	if err != nil {
		return faults.Wrap(faults.ModelSocketMissing, "", errModelSocket)
	}

	owner, err := files.SocketOwner(path, host.Owner)
	if err != nil || owner != os.Geteuid() {
		return faults.Wrap(faults.ModelSocketMissing, "", errModelSocket)
	}

	dialer := net.Dialer{Timeout: time.Second} //nolint:exhaustruct_v5 // Defaults fit a probe.

	conn, err := dialer.DialContext(ctx, "unix", path)
	if err == nil {
		_ = conn.Close()

		return nil
	}

	if errors.Is(err, syscall.ECONNREFUSED) {
		return faults.Wrap(faults.ModelSocketMissing, "", errModelSocket)
	}

	return nil
}

// Create boots a new unmanaged workload and returns its ID. A command becomes
// its main process. Repository copy messages go to stderr.
func (w Workloads) Create(
	ctx context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	if opts.Repository != "" {
		return w.createWithRepository(ctx, opts, command, stderr)
	}

	return create(
		ctx,
		opts,
		command,
		func(local vmprovider.Provider, spec workload.WorkloadSpec) error {
			local.Telemetry = w.Telemetry
			_, err := local.Launch(ctx, spec)

			return errors.Join(err)
		},
	)
}

// Run boots a workload with opts.Command as its main process and waits for it.
// opts.Remove deletes the workload afterwards. Without it, the new ID goes to
// stderr. A nil stdin gives the command an empty input. With a terminal in
// opts.Streams, stdin is that one, and it's in raw mode while the command runs.
func (w Workloads) Run(
	ctx context.Context, opts workload.LocalRun, stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	signals := make(chan os.Signal, 2) //nolint:mnd // A first and a second interrupt.

	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	var (
		attached   *vmprovider.Attached
		workloadID string
	)

	// The same signals cancel ctx, and so does a closed terminal until the
	// command has started. A canceled launch leaves no workload.
	launching, stop := hangup(ctx)
	defer stop()

	_, err := create(launching, opts.Options, opts.Command,
		func(local vmprovider.Provider, spec workload.WorkloadSpec) error {
			workloadID = spec.Labels[workloadLabel]
			spec.Streams = opts.Streams

			// The ID must be out before anything can take the terminal away.
			if !opts.Remove {
				_, err := fmt.Fprintln(stderr, spec.Labels[workloadLabel])
				if err != nil {
					return errors.Join(err)
				}
			}

			local.Telemetry = w.Telemetry
			launched, err := local.Run(launching, spec, vmprovider.Client{Remove: opts.Remove})
			attached = launched

			return errors.Join(err)
		})

	interrupted := launching.Err() != nil
	// From here on a hangup ends afakt, and the supervisor sees it go.
	stop()

	if interrupted {
		if attached != nil {
			err = deletion(workloadID, attached.Remove(context.WithoutCancel(ctx)))
		}

		return 0, errors.Join(interruption(notStarted), err)
	}

	if err != nil || attached == nil {
		return 0, err
	}

	code, killed, err := attend(ctx, attached, opts.Streams.Terminal != "",
		stdin, stdout, stderr, signals)

	return finishRun(code, err, opts.Remove, killed, func() error {
		return deletion(workloadID, attached.Remove(context.WithoutCancel(ctx)))
	})
}

// RunMain runs command as the main process of a new workload, without a terminal
// or input, copies its output, and removes the workload. The end of ctx stops the
// workload. The exit status is -1 if nobody knows it. With a known status, an error
// means that the removal isn't confirmed. Without one, [workload.ErrNotStarted]
// says that the process certainly didn't run. A write to stdout or stderr that
// doesn't return keeps the end of ctx from reaching the removal.
func (w Workloads) RunMain(
	ctx context.Context, opts workload.LocalOptions, command []string, stdout, stderr io.Writer,
) (string, int, error) {
	var (
		attached   *vmprovider.Attached
		workloadID string
	)

	_, err := create(ctx, opts, command,
		//coverage:ignore Only a real hypervisor runs a VM, as TestRunMain does.
		func(local vmprovider.Provider, spec workload.WorkloadSpec) error {
			workloadID = spec.Labels[workloadLabel]
			local.Telemetry = w.Telemetry
			launched, err := local.Run(ctx, spec, vmprovider.AgentClient(opts.Worker))
			attached = launched

			return errors.Join(err)
		})
	if err != nil || attached == nil { // The linter can't tell that launch sets it.
		return workloadID, unknownStatus, errors.Join(workload.ErrNotStarted, err)
	}

	code, err := attendHeadless(ctx, attached, stdout, stderr)

	return workloadID, code, err
}

// mainProcess is the main process of a new workload, which Follow starts.
type mainProcess interface {
	port.Process

	Follow(ctx context.Context, size *workload.TerminalSize, out, stderr io.Writer) error
}

// keyboard is the standard input of a run with -t, which is a terminal.
type keyboard struct{ *os.File }

// attend starts proc and sees it to its end.
func attend(
	ctx context.Context, proc mainProcess, terminal bool,
	stdin io.Reader, stdout, stderr io.Writer, signals <-chan os.Signal,
) (int, bool, error) {
	var size *workload.TerminalSize

	if file, ok := stdin.(*os.File); ok && terminal {
		stdin, size = keyboard{file}, usableSize(int(file.Fd()))
	}

	//nolint:contextcheck // The terminal lasts as long as wait, not as the command's context.
	return wait(proc, func() error {
		return proc.Follow(context.WithoutCancel(ctx), size, stdout, stderr)
	}, stdin, signals, termGrace)
}

// finishRun applies the cleanup result before adding any advice about the
// main process's exit status.
func finishRun(code int, err error, remove, killed bool, cleanup func() error) (int, error) {
	if remove && finished(err) {
		err = errors.Join(err, cleanup())
	}

	switch {
	case err != nil:
		return 0, err
	case code == killedStatus && !killed:
		return code, errMemory
	default:
		return code, nil
	}
}

// hangup returns ctx, also canceled by SIGHUP unless the caller ignores that,
// as under nohup.
func hangup(ctx context.Context) (context.Context, context.CancelFunc) {
	if signal.Ignored(syscall.SIGHUP) {
		return context.WithCancel(ctx)
	}

	return signal.NotifyContext(ctx, syscall.SIGHUP)
}

// finished says whether the wait left nothing running that needs a TERM. After
// another failure the command may still run, so the supervisor stops it, and
// deletes the workload, once afakt is gone.
func finished(err error) bool {
	return err == nil || errors.Is(err, context.Canceled) || errors.Is(err, workload.ErrStopped)
}

// create prepares a new workload that runs command, and launch boots it.
func create(ctx context.Context, opts workload.LocalOptions, command []string,
	launch func(vmprovider.Provider, workload.WorkloadSpec) error,
) (string, error) {
	err := checkCommand(command)
	if err != nil {
		return "", err
	}

	local, err := provider(ctx)
	if err != nil {
		return "", err
	}

	if opts.LLMProfile != "" {
		err = checkLink(ctx, local.Link)
		if err != nil {
			return "", err
		}

		local.Profile = opts.LLMProfile
	}

	local.Binary, err = program.Find("afakt-workload")
	if err != nil {
		return "", errors.Join(err)
	}

	err = prepare(local)
	if err != nil {
		return "", err
	}

	err = checkSpace(local.State, diskspace.Free)
	if err != nil {
		return "", err
	}

	return start(local, opts, command, launch)
}

// start gives the new workload an ID and launches it.
func start(local vmprovider.Provider, opts workload.LocalOptions, command []string,
	launch func(vmprovider.Provider, workload.WorkloadSpec) error,
) (string, error) {
	ref, err := resolveImage(opts.Image, local.Assets)
	if err != nil {
		return "", err
	}

	workloadID := rand.Text()

	var spec workload.WorkloadSpec

	spec.Labels = map[string]string{workloadLabel: workloadID}
	spec.ImageRef = ref
	spec.Command = command
	spec.AllowPrivate = slices.Clone(opts.AllowPrivate)

	err = deletion(workloadID, launch(local, spec))
	if errors.Is(err, workload.ErrStopped) {
		// The guest's console is lost, so name the likely cause.
		return "", fmt.Errorf("stopped while booting: if the log doesn't say why, "+
			"the image may lack a tool, or check %s: %w",
			filepath.Join(local.Assets, "workspace.ext4"), err)
	}

	if err != nil {
		return "", errors.Join(err)
	}

	return workloadID, nil
}

func resolveImage(image, assets string) (string, error) {
	if image != "" {
		ref, err := vmprovider.NormalizeImage(image)

		return ref, errors.Join(err)
	}

	// A prepared offline fixture contains the digest of its Alpine image.
	data, err := os.ReadFile(filepath.Join(assets, "digest")) //nolint:gosec // Operator assets dir.
	if err == nil {
		return "alpine@" + strings.TrimSpace(string(data)), nil
	}

	if errors.Is(err, os.ErrNotExist) {
		return "alpine", nil
	}

	return "", errors.Join(err)
}

// checkCommand refuses a command that wouldn't reach the guest as written. The
// error never repeats it.
func checkCommand(command []string) error {
	// A guest request is one frame of 64 KiB, and escaping can grow the text.
	const limit = 32 << 10

	data, err := json.Marshal(command)
	if err != nil {
		return errors.Join(err)
	}

	if len(data) > limit || slices.ContainsFunc(command, func(arg string) bool {
		return !utf8.ValidString(arg)
	}) {
		return fmt.Errorf("the command must be UTF-8 and at most 32 KiB: %w", os.ErrInvalid)
	}

	return nil
}

// enter finds a live workload whose main process hasn't ended. It gives a silent
// one until limit to answer, or until answerWait without a limit. The guest starts
// commands in the workspace.
//
//nolint:ireturn // The provider returns the Guest port.
func enter(ctx context.Context, workloadID string, limit time.Duration) (port.Guest, error) {
	guest, err := live(ctx, workloadID, cmp.Or(limit, answerWait))
	if err != nil {
		return nil, err
	}

	local, err := provider(ctx)
	if err != nil {
		return nil, err
	}

	status, ended, err := local.Exited(workloadID)
	if err != nil {
		return nil, errors.Join(err)
	}

	if ended {
		return nil, hasEnded(workloadID, status)
	}

	// Await in live needs the provider's own type, so this comes last.
	return workspaceGuest{Guest: guest}, nil
}

func hasEnded(workloadID string, status int) error {
	return fmt.Errorf("workload %q: its main process has ended with status %d: %w",
		workloadID, status, workload.ErrStopped)
}

//nolint:ireturn // The provider returns the Guest port.
func find(ctx context.Context, workloadID string) (port.Guest, error) {
	local, lost, err := lookup(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	if lost {
		status, ended, _ := local.Exited(workloadID)
		if ended {
			return nil, hasEnded(workloadID, status)
		}

		cause := "its supervisor is gone"

		reason := local.EndReason(workloadID)
		if reason != nil {
			cause += ": " + reason.Error()
		}

		return nil, fmt.Errorf("workload %q is lost: %s: run "+
			"'afakt workload delete --local %s' to delete it and its data: %w",
			workloadID, cause, workloadID, workload.ErrStopped)
	}

	guest, err := local.Adopt(workloadID) //nolint:contextcheck // Its watch outlives the caller.
	if err != nil {
		return nil, fmt.Errorf("workload %q: %w", workloadID, err)
	}

	return guest, nil
}

// live finds a workload that can take a command, and gives a silent one until
// limit to answer.
//
//nolint:ireturn // The provider returns the Guest port.
func live(ctx context.Context, workloadID string, limit time.Duration) (port.Guest, error) {
	guest, err := find(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	local, err := provider(ctx)
	if err != nil {
		return nil, err
	}

	if local.Booting(workloadID) {
		return nil, fmt.Errorf("workload %q is %w", workloadID, errBooting)
	}

	err = vmprovider.Await(ctx, guest, limit)
	if err != nil {
		return nil, fmt.Errorf("workload %q: %w", workloadID, err)
	}

	return guest, nil
}

// lookup says whether the supervisor of the workload with this ID is gone.
func lookup(ctx context.Context, workloadID string) (vmprovider.Provider, bool, error) {
	local, err := provider(ctx)
	if err != nil {
		return local, false, err
	}

	lost, err := local.Lost(workloadID)
	if err != nil {
		return local, false, refusal(workloadID, err)
	}

	return local, lost, nil
}

// refusal says why a command can't use the workload with this ID.
func refusal(workloadID string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no such local workload %q: %w", workloadID, os.ErrNotExist)
	}

	return fmt.Errorf("workload %q: %w", workloadID, err)
}

// View describes one local workload.
func (Workloads) View(ctx context.Context, workloadID string) (workload.LocalView, error) {
	var view workload.LocalView

	local, err := provider(ctx)
	if err != nil {
		return view, err
	}

	view, err = local.View(workloadID)
	if err != nil {
		return view, refusal(workloadID, err)
	}

	return view, nil
}

// List describes the local workloads, newest first.
func (Workloads) List(ctx context.Context) ([]workload.Local, error) {
	local, err := provider(ctx)
	if err != nil {
		return nil, err
	}

	found, skipped, err := local.List()
	for _, left := range skipped {
		slog.Warn("local workload folder not listed", "folder", left.Dir, "reason", left.Reason)
	}

	return found, errors.Join(err)
}

// Exec runs argv in a live local workload. A nil stdin gives it an empty input.
func (w Workloads) Exec(
	ctx context.Context,
	workloadID string,
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
) (int, error) {
	const bothSignals = 2

	signals := make(chan os.Signal, bothSignals)

	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	connect := func(ctx context.Context) (port.Guest, error) {
		return enter(ctx, workloadID, w.answerWait)
	}

	code, err := execute(ctx, connect, args, stdin, stdout, stderr, signals)
	if err != nil || code != killedStatus {
		return code, err
	}

	memory := fmt.Errorf(
		"%w; run 'afakt workload exec --local %s -- dmesg' to check",
		errMemory,
		workloadID,
	)

	return code, explainKilled(ctx, workloadID, code, memory)
}

// explainKilled resolves the workload's exit record before polling it.
func explainKilled(ctx context.Context, workloadID string, code int, otherwise error) error {
	local, err := provider(ctx)
	if err != nil {
		return otherwise
	}

	return whyKilled(code, func() (int, bool, error) { return local.Exited(workloadID) }, otherwise)
}

// Delete stops a local workload whose supervisor runs, or discards one without.
// Either way, its folder and disks are removed.
func (Workloads) Delete(ctx context.Context, workloadID string) error {
	local, lost, err := lookup(ctx, workloadID)
	if err != nil {
		return err
	}

	if lost {
		err = local.DiscardLost(workloadID)
		if err != nil {
			return fmt.Errorf("delete workload %q: %w", workloadID, err)
		}

		return nil
	}

	guest, err := find(ctx, workloadID)
	if err != nil {
		return err
	}

	err = guest.Kill(ctx)
	if err != nil && !errors.Is(err, workload.ErrFilesLeft) {
		return fmt.Errorf("delete workload %q: its supervisor holds its lock and didn't stop, "+
			"so its folder is kept: wait a moment and run the command again: %w", workloadID, err)
	}

	return deletion(workloadID, err)
}

func (w Workloads) createWithRepository(
	ctx context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	copying, stop := hangup(ctx)
	defer stop()

	var (
		local vmprovider.Provider
		spec  workload.WorkloadSpec
	)

	return createRepository(copying, opts.Repository, stderr, repositoryCreate{
		makeBundle: gitbundle.New,
		create: func(ctx context.Context, launch func() error) (string, error) {
			return create(
				ctx, opts, command,
				func(p vmprovider.Provider, s workload.WorkloadSpec) error {
					local, spec, local.Telemetry = p, s, w.Telemetry

					return launch()
				},
			)
		},
		launch: func(ctx context.Context) (port.Guest, error) { return local.Launch(ctx, spec) },
		send:   sendRepository,
	})
}

// wait sees a main process to its end. A first signal goes to it, and a second
// one stops waiting. TERM asks afakt to end, so a kill follows it in grace.
// The bool reports whether that kill fired, so Run doesn't blame memory. start
// runs beside the signals, because a guest may never answer it. A non-nil stdin
// copies input once start succeeds. A keyboard is in raw mode from then until wait
// returns, and Ctrl-C is a key of the process.
//
//nolint:cyclop,gocognit // One loop over all that can happen to a main process.
func wait(
	proc port.Process, start func() error, stdin io.Reader,
	signals <-chan os.Signal, grace time.Duration,
) (_ int, _ bool, err error) {
	//nolint:exhaustruct_v5 // Remaining fields hold wait state populated as events arrive.
	state := &mainWait{
		proc: proc, stdin: stdin, grace: grace,
		done: make(chan struct{}), started: make(chan error, 1),
	}

	defer func() {
		if state.killTimer != nil {
			state.killTimer.Stop()
		}

		if state.restore != nil {
			err = errors.Join(err, state.restore())
		}
	}()

	go state.run(start)

	for {
		select {
		case <-state.done:
			return state.finish()
		case startErr := <-state.started:
			state.started = nil

			attachErr := state.attach(startErr == nil)
			if attachErr != nil {
				return 0, false, attachErr
			}
		case sig := <-signals:
			sigErr := state.signal(sig)
			if sigErr != nil {
				return 0, false, sigErr
			}
		case inputErr := <-state.inputEnded:
			state.inputEnded = nil

			readErr := state.onInputErr(inputErr)
			if readErr != nil {
				return 0, false, readErr
			}
		case <-state.endDue:
			state.endDue = nil
			state.endInput(len(signals) == 0)
		}
	}
}

type mainWait struct {
	proc  port.Process
	stdin io.Reader
	grace time.Duration

	exit        workload.Exit
	waitErr     error
	interrupted bool
	killed      atomic.Bool
	killTimer   *time.Timer
	input       *inputReader
	inputEnded  <-chan error
	endDue      <-chan time.Time
	done        chan struct{}
	started     chan error
	restore     func() error // Set while the keyboard is in raw mode.
	panicked    any          // What run panicked with, for wait to pass on.
}

func (m *mainWait) run(start func() error) {
	defer close(m.done)
	// A panic here would end afakt with the terminal still in raw mode.
	defer func() { m.panicked = recover() }()

	startErr := start()
	m.started <- startErr

	if startErr != nil {
		m.waitErr = startErr

		return
	}

	m.exit, m.waitErr = m.proc.Wait()
}

func (m *mainWait) finish() (int, bool, error) {
	if m.panicked != nil {
		panic(m.panicked)
	}

	if m.waitErr != nil && m.input != nil {
		m.waitErr = fmt.Errorf("%w%s", m.waitErr, m.input.missing())
	}

	return m.exit.Code, m.killed.Load(), errors.Join(m.waitErr)
}

func (m *mainWait) attach(running bool) error {
	keys, terminal := m.stdin.(keyboard)

	switch {
	case !running: // Wait returns why.
	case terminal: // Also after a signal: the program got it, and may go on.
		return m.openKeyboard(keys)
	case !m.interrupted && m.stdin != nil:
		m.input = passInput(m.stdin, m.proc.Stdin())
		m.inputEnded = m.input.ended
	}

	return nil
}

func (m *mainWait) openKeyboard(keys keyboard) error {
	gone := make(chan error, 1)

	restore, err := console(context.Background(), int(keys.Fd()), m.proc, nil,
		func(failed error) {
			// A write fails once the program has ended, and its status says how.
			if errors.Is(failed, errTerminalRead) {
				gone <- failed
			}
		})
	if err != nil {
		// Without its terminal, the program would wait for keys forever.
		return errors.Join(err, m.proc.Signal(workload.Kill))
	}

	m.restore, m.inputEnded = restore, gone

	return nil
}

func (m *mainWait) signal(sig os.Signal) error {
	if m.interrupted {
		return interruption(stoppedWaiting)
	}

	m.interrupted = true
	if m.input != nil {
		m.input.stopped.Store(true)
	}

	// The send must not delay a second interrupt.
	go func() { _ = m.proc.Signal(guestSignal(sig)) }()

	if sig == syscall.SIGTERM {
		m.killTimer = time.AfterFunc(m.grace, func() {
			m.killed.Store(true)
			_ = m.proc.Signal(workload.Kill)
		})
	}

	return nil
}

func (m *mainWait) onInputErr(inputErr error) error {
	// The terminal is gone. The supervisor hangs the program up once afakt is.
	if m.restore != nil {
		return fmt.Errorf("%s: %w", stoppedWaiting, inputErr)
	}

	if inputErr != nil && m.input != nil {
		return errors.Join(
			fmt.Errorf("read standard input: %w%s", inputErr, m.input.missing()),
			m.proc.Signal(workload.Kill),
		)
	}

	m.endDue = time.After(endDelay)

	return nil
}

func (m *mainWait) endInput(noPendingSignal bool) {
	if noPendingSignal && !m.interrupted && m.input != nil {
		m.input.end()
	}
}

// ServerPuller returns the private-image puller that this host's server uses.
func ServerPuller() port.ImagePuller { return PullImage }

// PullImage is a [port.ImagePuller].
func PullImage(
	ctx context.Context, token port.SecretValue, cache, reference string,
) (string, error) {
	return imagePull{transport: nil, verify: nil}.pull(ctx, token, cache, reference)
}

// imagePull holds what tests replace. The zero value asks GitHub's registry and
// checks who signed the image.
type imagePull struct {
	transport http.RoundTripper
	verify    func(ctx context.Context, digest string, bundles [][]byte, trustDir string) error
}

func (p imagePull) pull(
	ctx context.Context, token port.SecretValue, cache, reference string,
) (string, error) {
	digest, err := p.fetch(ctx, token, cache, reference)

	switch {
	case err == nil:
		return digest, nil
	case ctx.Err() != nil:
		return "", errors.Join(ctx.Err())
	}

	return "", pullFailure(err)
}

// fetch fills the cache, and returns the digest whose signature it checked.
func (p imagePull) fetch(
	ctx context.Context, token port.SecretValue, cache, reference string,
) (string, error) {
	held, err := imagecache.Use(ctx, cache)
	if err != nil {
		return "", errors.Join(err)
	}
	defer func() { _ = held.Unlock() }()

	// Only the cache is wanted, and not the image's layout.
	layout, err := os.MkdirTemp("", "afakt-image-*")
	if err != nil {
		return "", errors.Join(err)
	}
	defer func() { _ = os.RemoveAll(layout) }()

	verify := p.verify
	if verify == nil {
		verify = releasebundle.VerifyImage
	}

	var (
		signed  string
		fetcher vmimage.Fetcher
	)

	fetcher.Cache, fetcher.Transport = cache, p.transport
	fetcher.Credential.Username, fetcher.Credential.Password = imageAccount, string(token.Reveal())
	fetcher.Verify = func(ctx context.Context, digest string, bundles [][]byte) error {
		signed = digest

		return verify(ctx, digest, bundles, filepath.Join(cache, "sigstore"))
	}

	separator := ":"
	if strings.Contains(reference, ":") { // Only a digest has one.
		separator = "@"
	}

	_, err = fetcher.Image(ctx, workload.PrivateImage+separator+reference, runtime.GOARCH, layout)

	return signed, errors.Join(err)
}

// The errortype analyzer needs these to know how the package uses the types.
var (
	_ error = syscall.Errno(0)
	_ error = (*fs.PathError)(nil)
)

// pullFailure says what went wrong in fixed words, because err can quote the
// registry, a certificate, or an address.
func pullFailure(err error) *port.ImageError {
	kind, reason := port.ErrImagePull, "the registry or the download failed"

	switch {
	case errors.Is(err, releasebundle.ErrSignature), errors.Is(err, vmimage.ErrTooManySignatures),
		errors.Is(err, vmimage.ErrSignatureGone):
		kind, reason = port.ErrImageUnsigned, ""
	case errors.Is(err, errdef.ErrNotFound):
		kind, reason = port.ErrImageNotFound, ""
	case errors.Is(err, registryhttp.ErrRefused):
		kind, reason = port.ErrImageRefused, ""
	case errors.Is(err, releasebundle.ErrTrustedRoot):
		reason = "Sigstore's trusted root can't be loaded"
	case errors.Is(err, registryhttp.ErrOrigin):
		reason = "the registry asked for the sign-in at another address"
	case errors.Is(err, faults.ErrSilent), errors.Is(err, io.ErrUnexpectedEOF),
		errors.Is(err, vmimage.ErrMismatch), errors.Is(err, vmimage.ErrShort):
		reason = "the transfer was interrupted or damaged"
	case errors.Is(err, syscall.ENOSPC):
		reason = "the disk is full"
	case errors.As(err, new(*fs.PathError)):
		reason = "the cache can't be used"
	}

	return &port.ImageError{Kind: kind, Reason: reason}
}
