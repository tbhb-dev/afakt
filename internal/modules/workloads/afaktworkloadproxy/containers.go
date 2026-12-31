// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	// mainTask names the main process of the workload's main container.
	mainTask = "main"
	// lossLimit is how long a failed call may take to turn out as the end of the guest's connection.
	lossLimit = time.Second
)

// containers carries out the orders of the supervisor on the containers in the guest, and says what happens to the
// main one. The supervisor reads none of the guest's words: what it gets of them is in a [workloads.ProxyMessage].
type containers struct {
	ready     chan struct{} // closes once the guest has signed in
	over      chan struct{} // closes once the proxy takes no more orders
	lost      chan struct{} // closes once the guest's connection has ended
	abandoned chan struct{} // closes once nobody takes messages anymore
	abandon   func()
	messages  chan workloads.ProxyMessage

	guest *guestclient.Session // set before ready closes

	mu       sync.Mutex
	name     string         // The main container's, once it's there.
	quiet    bool           // Nothing new sends messages.
	watching sync.WaitGroup // the goroutines that send messages
}

func newContainers() *containers {
	made := &containers{
		ready: make(chan struct{}), over: make(chan struct{}), lost: make(chan struct{}),
		abandoned: make(chan struct{}), abandon: nil, messages: make(chan workloads.ProxyMessage),
		guest: nil, mu: sync.Mutex{}, name: "", quiet: false, watching: sync.WaitGroup{},
	}
	made.abandon = sync.OnceFunc(func() { close(made.abandoned) })

	return made
}

// Messages gives each message once, and closes once no more come.
func (c *containers) Messages() <-chan workloads.ProxyMessage { return c.messages }

func message(
	kind workloads.ProxyMessageKind, set func(*workloads.ProxyMessage),
) workloads.ProxyMessage {
	said := workloads.ProxyMessage{
		Kind: kind, Certificate: "", Stream: 0, Data: nil, Code: nil, Problem: "",
	}
	if set != nil {
		set(&said)
	}

	return said
}

// Create sets the guest's clock, and creates the main container.
func (c *containers) Create(ctx context.Context, container workloads.GuestContainer) error {
	guest, err := c.session(ctx)
	if err != nil {
		return err
	}

	err = setClock(ctx, guest)
	if err != nil {
		return err
	}

	_, err = guest.CreateContainerWithResponse(ctx, create(container))
	if err != nil {
		return refused(err)
	}

	c.mu.Lock()
	c.name = container.Name
	c.mu.Unlock()

	return nil
}

func setClock(ctx context.Context, guest *guestclient.Session) error {
	_, err := guest.SyncClockWithResponse(ctx, guestclient.Clock{
		Now: time.Now().UTC().Format(time.RFC3339Nano),
	})

	return refused(err)
}

// Hydrate sets the guest's clock, and has the guest put the files of a repository into the workspace.
func (c *containers) Hydrate(
	ctx context.Context, wanted workloads.GuestHydration,
) (workloads.WorkspaceStatus, error) {
	var none workloads.WorkspaceStatus

	guest, err := c.session(ctx)
	if err != nil {
		return none, err
	}

	// A clone over HTTPS needs the time of day.
	err = setClock(ctx, guest)
	if err != nil {
		return none, err
	}

	answer, err := guest.HydrateWorkspaceWithResponse(ctx, hydration(wanted))
	if err != nil {
		return none, refused(err)
	}

	status := workloads.WorkspaceStatus{Commit: "", Branch: ""}
	if answer.JSON200 != nil && answer.JSON200.Commit != nil {
		status.Commit = *answer.JSON200.Commit
	}

	if answer.JSON200 != nil && answer.JSON200.Branch != nil {
		status.Branch = *answer.JSON200.Branch
	}

	return status, nil
}

func hydration(wanted workloads.GuestHydration) guestclient.Hydrate {
	request := guestclient.Hydrate{
		Uid: wanted.UID, Gid: wanted.GID, Names: given(wanted.Names), Git: nil,
	}
	if wanted.Git != nil {
		request.Git = &guestclient.HydrateGit{
			Repository: wanted.Git.Repository, Ref: named(wanted.Git.Ref),
			Branch: named(wanted.Git.Branch), CreateBranch: &wanted.Git.CreateBranch,
		}
	}

	return request
}

func create(container workloads.GuestContainer) guestclient.ContainerCreate {
	security := guestclient.Security{
		Exec: guestclient.TaskSecurity{
			Landlock: guestclient.LandlockRules(container.Security.Exec),
		},
		Main: nil,
	}
	if container.Security.Main != "" {
		security.Main = &guestclient.TaskSecurity{
			Landlock: guestclient.LandlockRules(container.Security.Main),
		}
	}

	return guestclient.ContainerCreate{
		Name: container.Name, Disk: container.Disk, Digest: container.Digest,
		Names: given(container.Names), Args: given(container.Args), Env: given(container.Env),
		ImageEnv: given(container.ImageEnv), User: container.User, Security: security,
		WorkingDir: named(container.WorkingDir), CaCertificate: named(container.CACertificate),
		Hold: container.Hold, Tty: container.TTY, Stdin: container.Stdin,
	}
}

func given(list []string) *[]string {
	if len(list) == 0 {
		return nil
	}

	return &list
}

func named(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}

// Start starts the main container, and from then on sends its output and its end.
func (c *containers) Start(ctx context.Context) error {
	guest, err := c.session(ctx)
	if err != nil {
		return err
	}

	name, task := c.container(), mainTask

	_, err = guest.StartContainerWithResponse(
		ctx, name, guestclient.ContainerStart{TaskId: &task, TtySize: nil},
	)
	if err != nil {
		return refused(err)
	}

	// Each goes on past this order. The end of the guest's session ends them.
	life := context.WithoutCancel(ctx)

	c.watch(func() { c.output(life, guest) })
	c.watch(func() { c.exit(life, guest, name) })

	return nil
}

// SendInput gives the main process data as its whole standard input, and then the end of it. A process that can't get
// all of it never sees that end.
func (c *containers) SendInput(ctx context.Context, data []byte) error {
	guest, err := c.session(ctx)
	if err != nil {
		return err
	}

	input, err := guest.Input(ctx, mainTask)
	if err != nil {
		return refused(err)
	}

	// A close without CloseWrite leaves the input open in the guest.
	defer func() { _ = input.Close() }()

	if len(data) > 0 {
		_, err = input.Write(data)
		if err != nil {
			return refused(err)
		}
	}

	return refused(input.CloseWrite(ctx))
}

// cut shortens text, which can have the guest's words, to limit bytes of valid UTF-8.
func cut(text string, limit int) string {
	return strings.ToValidUTF8(text[:min(len(text), limit)], "")
}

// Signal sends the main container a signal.
func (c *containers) Signal(ctx context.Context, signal workloads.GuestSignal) error {
	guest, err := c.session(ctx)
	if err != nil {
		return err
	}

	_, err = guest.SignalContainerWithResponse(
		ctx, c.container(), guestclient.Signal{Signal: guestclient.SignalName(signal)},
	)

	return refused(err)
}

// Health asks the guest for its health.
func (c *containers) Health(ctx context.Context) (workloads.GuestHealth, error) {
	var none workloads.GuestHealth

	guest, err := c.session(ctx)
	if err != nil {
		return none, err
	}

	answer, err := guest.HealthWithResponse(ctx)
	if err != nil {
		return none, refused(err)
	}

	ready := answer.JSON200.ContainerdReady

	return workloads.GuestHealth{
		Uptime:          time.Duration(answer.JSON200.UptimeMs) * time.Millisecond,
		ContainerdReady: ready != nil && *ready,
	}, nil
}

// Save shuts the guest down, and says whether it saved the workspace.
func (c *containers) Save(ctx context.Context) (bool, error) {
	guest, err := c.session(ctx)
	if err != nil {
		return false, err
	}

	answer, err := guest.ShutdownWithResponse(ctx, guestclient.Shutdown{GraceMs: nil})
	if err != nil {
		return false, refused(err)
	}

	return answer.JSON200 != nil &&
		slices.Contains(answer.JSON200.Saved, guestclient.SavedDiskWorkspace), nil
}

// open takes the guest's session, and says that the guest has signed in.
func (c *containers) open(guest *guestclient.Session, certificate string) {
	c.guest = guest
	close(c.ready)

	c.watch(func() {
		c.send(message(workloads.ProxySignedIn, func(m *workloads.ProxyMessage) {
			m.Certificate = certificate
		}))
	})
}

// end waits for what still has to be said, for at most lastLimit, and then closes the messages.
func (c *containers) end() {
	c.hush()
	close(c.over)

	timer := time.AfterFunc(lastLimit, c.abandon)
	defer timer.Stop()

	c.watching.Wait()
	close(c.messages)
}

// disconnected says that the guest's connection has ended, after everything that was still on its way. Orders for the
// guest are refused from here on. ctx ends the wait for a supervisor that takes nothing.
func (c *containers) disconnected(ctx context.Context, problem string) {
	c.hush()
	close(c.lost)
	c.watching.Wait()

	said := message(workloads.ProxyDisconnected, func(m *workloads.ProxyMessage) {
		m.Problem = cut(problem, workloads.MaxProxyProblem)
	})

	select {
	case c.messages <- said:
	case <-c.abandoned:
	case <-ctx.Done():
	}
}

// hush lets nothing new send messages.
func (c *containers) hush() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.quiet = true
}

// watch runs send, which sends messages, unless the proxy is ending or has lost the guest.
func (c *containers) watch(send func()) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.quiet {
		c.watching.Go(send)
	}
}

func (c *containers) send(said workloads.ProxyMessage) {
	select {
	case c.messages <- said:
	case <-c.abandoned:
	}
}

// session waits for the guest's sign-in.
func (c *containers) session(ctx context.Context) (*guestclient.Session, error) {
	select {
	case <-c.ready:
		return c.guest, nil
	case <-c.lost:
		return nil, refused(guestclient.ErrSessionEnded)
	case <-c.over:
		return nil, refused(guestclient.ErrSessionEnded)
	case <-ctx.Done():
		return nil, refused(context.Cause(ctx))
	}
}

func (c *containers) container() string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.name
}

// output sends the main process's output until its end.
func (c *containers) output(ctx context.Context, guest *guestclient.Session) {
	problem := ""

	defer func() {
		c.send(message(workloads.ProxyOutputEnd, func(m *workloads.ProxyMessage) {
			m.Problem = cut(problem, workloads.MaxProxyProblem)
		}))
	}()

	stream, err := guest.Output(ctx, mainTask, 0)
	if err != nil {
		problem = "open main output: " + err.Error()

		return
	}

	defer func() { _ = stream.Close() }()

	dropped := false

	for {
		event, err := stream.Next()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				problem = "read main output: " + err.Error()
			}

			return
		}

		switch event.Type {
		case guestclient.TaskEventTypeStdout:
			c.data(workloads.GuestStdout, event.Data)
		case guestclient.TaskEventTypeStderr:
			c.data(workloads.GuestStderr, event.Data)
		case guestclient.TaskEventTypeExit:
			return
		case guestclient.TaskEventTypeTruncated:
			if !dropped { // Once, however often the guest says so.
				c.send(message(workloads.ProxyOutputGap, nil))
			}

			dropped = true
		}
	}
}

// data sends a piece of output. The guest's client takes no event with more than [workloads.MaxProxyData] bytes.
func (c *containers) data(stream workloads.GuestStream, data []byte) {
	if len(data) == 0 {
		return
	}

	c.send(message(workloads.ProxyOutput, func(m *workloads.ProxyMessage) {
		m.Stream, m.Data = stream, slices.Clone(data)
	}))
}

// exit sends the main container's end.
func (c *containers) exit(ctx context.Context, guest *guestclient.Session, name string) {
	answer, err := guest.ContainerExitWithResponse(ctx, name)
	if err != nil {
		select {
		case <-guest.Done():
			return // The connection took the answer with it, and [containers.disconnected] says so.
		case <-time.After(lossLimit):
		}
	}

	c.send(message(workloads.ProxyExited, func(m *workloads.ProxyMessage) {
		switch {
		case err != nil:
			m.Problem = cut(err.Error(), workloads.MaxProxyProblem)
		case answer.JSON200 != nil:
			m.Code = answer.JSON200.Code
		}
	}))
}

// words is the text of a refused order.
type words string

func (w words) Error() string { return string(w) }

// refused is why an order didn't get done, as the control socket says it. Apart from the guest's own refusal, the
// text is fixed.
func refused(err error) error {
	if err == nil {
		return nil
	}

	failure := func(kind workloads.GuestErrorKind, reason, message string) error {
		return &workloads.GuestError{Kind: kind, Reason: reason, Err: words(message)}
	}

	guest, answered := errors.AsType[*guestclient.GuestError](err)

	switch {
	case answered && guest.Status >= http.StatusBadRequest:
		return failure(
			refusedKind(guest.Status), guest.Reason, strings.ToValidUTF8(guest.Message, ""),
		)
	case errors.Is(err, guestclient.ErrBusy):
		return failure(
			workloads.GuestResourceExhausted, "too_many_requests", guestclient.ErrBusy.Error(),
		)
	case errors.Is(err, guestclient.ErrSlow):
		return failure(
			workloads.GuestDeadlineExceeded, "guest_slow", guestclient.ErrSlow.Error(),
		)
	case errors.Is(err, guestclient.ErrSessionEnded), errors.Is(err, guestclient.ErrViolation):
		return failure(
			workloads.GuestUnavailable, "session_ended", guestclient.ErrSessionEnded.Error(),
		)
	default:
		return failure(
			workloads.GuestUnavailable, "relay_failed", "the call to the guest failed",
		)
	}
}

func refusedKind(status int) workloads.GuestErrorKind {
	// The guest uses HTTP 499 for calls canceled by the host.
	const statusCanceled = 499

	switch status {
	case http.StatusBadRequest:
		return workloads.GuestInvalid
	case http.StatusNotFound:
		return workloads.GuestNotFound
	case http.StatusConflict:
		return workloads.GuestAlreadyExists
	case http.StatusPreconditionFailed:
		return workloads.GuestFailedPrecondition
	case http.StatusTooManyRequests:
		return workloads.GuestResourceExhausted
	case http.StatusGatewayTimeout:
		return workloads.GuestDeadlineExceeded
	case http.StatusBadGateway, http.StatusServiceUnavailable:
		return workloads.GuestUnavailable
	case statusCanceled:
		return workloads.GuestCanceled
	default:
		return workloads.GuestInternal
	}
}
