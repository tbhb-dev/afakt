// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// maxAnswer is the most bytes of the proxy's answer to an order: a refusal with each byte of its text escaped.
const maxAnswer = 16 << 10

// The most time that the supervisor gives each order. Each is a little over the proxy's own limit on the guest, so
// that the proxy's answer comes first.
const (
	createLimit  = time.Hour + time.Minute // The call waits for a paused guest.
	hydrateLimit = 12 * time.Minute        // A clone of 10 minutes, which the guest ends.
	startLimit   = 2 * time.Minute
	signalLimit  = 8 * time.Second
	healthLimit  = 4 * time.Second
	serverLimit  = 4 * time.Second
	saveLimit    = 75 * time.Second // A save of 10 s, and the longest grace period of 60 s.
)

var errDialed = errors.New("the workload proxy has one connection")

// orders gives the workload proxy the supervisor's orders, on the socket pair that only the two have.
type orders struct {
	conn   *http.ClientConn
	client *api.Client
	// broken gets the first answer to an order that isn't one of the proxy's.
	broken chan error
}

// openOrders starts HTTP/2 on conn, without TLS. It dials nothing.
func openOrders(ctx context.Context, conn net.Conn) (*orders, error) {
	accepted := make(chan net.Conn, 1)
	accepted <- conn

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	// A socket of this computer has no faults, so it gets no pings and no limit on a write.
	transport := serverlink.NewTransport(&protocols, 0, 0, 0)
	transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
		select {
		case conn := <-accepted:
			return conn, nil
		default:
			return nil, errDialed
		}
	}

	started, err := transport.NewClientConn(ctx, "http", "proxy:80")
	if err != nil {
		return nil, fmt.Errorf("start the workload proxy's connection: %w", err)
	}

	client, err := api.NewClient("http://proxy", api.WithHTTPClient(doer{started}))
	if err != nil {
		return nil, fmt.Errorf("make the workload proxy's client: %w", err)
	}

	return &orders{conn: started, client: client, broken: make(chan error, 1)}, nil
}

// doer hands the generated client's requests to the one connection.
type doer struct{ conn *http.ClientConn }

// Do sends the request.
func (d doer) Do(request *http.Request) (*http.Response, error) {
	response, err := d.conn.RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("to the workload proxy: %w", err)
	}

	return response, nil
}

func (o *orders) close() { _ = o.conn.Close() }

// messages asks for what the proxy has to say, until ctx ends. The answer has to start before late fires.
func (o *orders) messages(ctx context.Context, late <-chan time.Time) (*inbox, error) {
	// The request's context holds for the whole answer, so a time limit on it would cut the messages off.
	asking, stop := context.WithCancelCause(ctx)
	answered, waited := make(chan struct{}), make(chan struct{})

	go func() {
		defer close(waited)

		select {
		case <-late:
			stop(errSilent)
		case <-answered:
		}
	}()

	response, err := o.client.GetMessages(asking)

	close(answered)
	<-waited

	if errors.Is(context.Cause(asking), errSilent) {
		if err == nil && response != nil {
			_ = response.Body.Close()
		}

		return nil, errSilent
	}

	if err != nil || response == nil {
		stop(nil)

		return nil, fmt.Errorf("ask for the workload proxy's messages: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()

		return nil, errUnknown
	}

	received := &inbox{
		messages: make(chan workloads.ProxyMessage), err: nil,
		connect: make(chan struct{}, 1), refused: make(chan struct{}, 1),
	}

	go received.read(ctx, response.Body)

	return received, nil
}

// lost is the error of an order whose answer never came.
func lost(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("the order to the workload proxy: %w", ctx.Err())
	}

	return fmt.Errorf("%w: %w", control.ErrGuestLost, err)
}

// sending sends one order.
type sending func(context.Context) (*http.Response, error)

// give gives the proxy one order, within limit, and reads its answer. into is nil for an order whose answer has no
// body.
func (o *orders) give(ctx context.Context, limit time.Duration, into any, send sending) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	return o.carry(ctx, into, send)
}

// carry is [orders.give] for as long as ctx lasts.
func (o *orders) carry(ctx context.Context, into any, send sending) error {
	response, err := send(ctx)
	if err != nil || response == nil {
		return lost(ctx, err)
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer+1))
	if err != nil {
		return lost(ctx, err)
	}

	if len(body) > maxAnswer {
		return o.breaks(errOversized)
	}

	return o.judge(response.StatusCode, body, into)
}

// judge is what an answer of the proxy says about its order.
func (o *orders) judge(status int, body []byte, into any) error {
	switch {
	case status == http.StatusNoContent && into == nil:
		return nil
	case status == http.StatusOK && into != nil && decodes(body, into):
		return nil
	case status == http.StatusBadGateway:
		var said api.Refusal

		if decodes(body, &said) && fits(said) {
			return refusal(said)
		}
	}

	return o.breaks(errUnknown)
}

// fits says whether a refusal is of a known kind, within its limits.
func fits(said api.Refusal) bool {
	return said.Kind.Valid() && len(said.Reason) <= workloads.MaxProxyReason &&
		len(said.Message) <= workloads.MaxProxyProblem
}

// required are the fields that each answer of the proxy has to have.
func required(into any) []string {
	switch into.(type) {
	case *api.Hydrated:
		return []string{"commit"}
	case *api.Health:
		return []string{"uptimeMs", "containerdReady"}
	case *api.Saved:
		return []string{"workspace"}
	case *api.Refusal:
		return []string{"kind", "reason", "message"}
	default:
		return nil
	}
}

// decodes reads body into into, and says whether it has each required field and no unknown one. A null field is a
// missing one.
func decodes(body []byte, into any) bool {
	var sent map[string]jsontext.Value

	if json.Unmarshal(body, &sent) != nil {
		return false
	}

	for _, field := range required(into) {
		if kind := sent[field].Kind(); kind == 0 || kind == 'n' {
			return false
		}
	}

	return json.Unmarshal(body, into, json.RejectUnknownMembers(true)) == nil
}

// breaks ends the instance for an answer that isn't one of the proxy's.
func (o *orders) breaks(why error) error {
	select {
	case o.broken <- why:
	default:
	}

	return fmt.Errorf("%w: %w", control.ErrSessionEnded, why)
}

// words is the text of a refused order.
type words string

func (w words) Error() string { return string(w) }

// refusal is the error of an order that the proxy says didn't get done, as the control socket says it.
func refusal(said api.Refusal) error {
	return controlError(&workloads.GuestError{
		Kind: refusalKind(said.Kind), Reason: said.Reason, Err: words(said.Message),
	})
}

func refusalKind(kind api.RefusalKind) workloads.GuestErrorKind {
	switch kind {
	case api.RefusalKindInvalid:
		return workloads.GuestInvalid
	case api.RefusalKindNotFound:
		return workloads.GuestNotFound
	case api.RefusalKindAlreadyExists:
		return workloads.GuestAlreadyExists
	case api.RefusalKindFailedPrecondition:
		return workloads.GuestFailedPrecondition
	case api.RefusalKindResourceExhausted:
		return workloads.GuestResourceExhausted
	case api.RefusalKindDeadlineExceeded:
		return workloads.GuestDeadlineExceeded
	case api.RefusalKindUnavailable:
		return workloads.GuestUnavailable
	case api.RefusalKindCanceled:
		return workloads.GuestCanceled
	case api.RefusalKindInternal:
	}

	return workloads.GuestInternal
}

func (o *orders) create(ctx context.Context, container workloads.GuestContainer) error {
	return o.give(ctx, createLimit, nil, func(ctx context.Context) (*http.Response, error) {
		return o.client.CreateContainer(ctx, order(container))
	})
}

// hydrate has the guest put the files of wanted's repository into the workspace, and says what it started with.
func (o *orders) hydrate(
	ctx context.Context, wanted workloads.GuestHydration,
) (workloads.WorkspaceStatus, error) {
	var (
		said api.Hydrated
		none workloads.WorkspaceStatus
	)

	err := o.give(ctx, hydrateLimit, &said, func(ctx context.Context) (*http.Response, error) {
		return o.client.HydrateWorkspace(ctx, hydration(wanted))
	})
	if err != nil {
		return none, err
	}

	status := workloads.WorkspaceStatus{Commit: said.Commit, Branch: ""}
	if said.Branch != nil {
		status.Branch = *said.Branch
	}

	if len(status.Commit) > workloads.MaxProxyCommit ||
		len(status.Branch) > workloads.MaxProxyBranch {
		return none, o.breaks(errOversized)
	}

	return status, nil
}

// hydration is a repository for the workspace as the API has it. wanted has one.
func hydration(wanted workloads.GuestHydration) api.Hydrate {
	git := api.HydrateGit{
		Repository:   wanted.Git.Repository,
		CreateBranch: wanted.Git.CreateBranch,
		Ref:          nil,
		Branch:       nil,
	}
	if wanted.Git.Ref != "" {
		git.Ref = &wanted.Git.Ref
	}

	if wanted.Git.Branch != "" {
		git.Branch = &wanted.Git.Branch
	}

	made := api.Hydrate{Uid: wanted.UID, Gid: wanted.GID, Git: git, Names: nil}
	if len(wanted.Names) > 0 {
		made.Names = &wanted.Names
	}

	return made
}

// input gives the main process its whole standard input, and then the end of it. The answer comes once the process
// has taken it all, however slowly it reads, so only ctx, which is the boot's, limits the order.
func (o *orders) input(ctx context.Context, data []byte) error {
	return o.carry(ctx, nil, func(ctx context.Context) (*http.Response, error) {
		return o.client.SendInputWithBody(ctx, "application/octet-stream", bytes.NewReader(data))
	})
}

// access gives the proxy what it needs to reach the server, in place of all that it had.
func (o *orders) access(ctx context.Context, set api.Access) error {
	return o.give(ctx, orderLimit, nil, func(ctx context.Context) (*http.Response, error) {
		return o.client.ReplaceAccess(ctx, set)
	})
}

// order is a container as the API has it. It has no terminal.
func order(container workloads.GuestContainer) api.Container {
	made := api.Container{
		Name: container.Name, Disk: container.Disk, Digest: container.Digest, User: container.User,
		Stdin:        container.Stdin,
		ExecLandlock: api.ContainerExecLandlock(container.Security.Exec), MainLandlock: nil,
		Names: nil, Args: nil, Env: nil, ImageEnv: nil, WorkingDir: nil, CaCertificate: nil,
	}

	if container.Security.Main != "" {
		made.MainLandlock = new(api.ContainerMainLandlock(container.Security.Main))
	}

	for list, given := range map[**[]string][]string{
		&made.Names: container.Names, &made.Args: container.Args,
		&made.Env: container.Env, &made.ImageEnv: container.ImageEnv,
	} {
		if len(given) > 0 {
			*list = &given
		}
	}

	if container.WorkingDir != "" {
		made.WorkingDir = &container.WorkingDir
	}

	if container.CACertificate != "" {
		made.CaCertificate = &container.CACertificate
	}

	return made
}

func (o *orders) start(ctx context.Context) error {
	return o.give(ctx, startLimit, nil, func(ctx context.Context) (*http.Response, error) {
		return o.client.StartContainer(ctx)
	})
}

func (o *orders) signal(ctx context.Context, signal string) error {
	return o.give(ctx, signalLimit, nil, func(ctx context.Context) (*http.Response, error) {
		return o.client.SignalContainer(ctx, api.Signal{Signal: api.SignalSignal(signal)})
	})
}

func (o *orders) health(ctx context.Context) (workloads.GuestHealth, error) {
	var said api.Health

	err := o.give(ctx, healthLimit, &said, func(ctx context.Context) (*http.Response, error) {
		return o.client.GetHealth(ctx)
	})

	return workloads.GuestHealth{
		Uptime:          time.Duration(said.UptimeMs) * time.Millisecond,
		ContainerdReady: said.ContainerdReady,
	}, err
}

// save shuts the guest down, and says whether it saved the workspace.
func (o *orders) save(ctx context.Context) (bool, error) {
	var said api.Saved

	err := o.give(ctx, saveLimit, &said, func(ctx context.Context) (*http.Response, error) {
		return o.client.SaveWorkspace(ctx)
	})

	return said.Workspace, err
}

// nameServers gives the proxy the host's name servers.
func (o *orders) nameServers(ctx context.Context, servers []netip.AddrPort) error {
	listed := make([]string, len(servers))
	for i, server := range servers {
		listed[i] = server.String()
	}

	return o.give(ctx, serverLimit, nil, func(ctx context.Context) (*http.Response, error) {
		return o.client.SetNameServers(ctx, api.NameServers{Servers: listed})
	})
}
