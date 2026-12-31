// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// maxAnswer is the most bytes of the proxy's answer to an order: a refusal with each byte of its text escaped.
const maxAnswer = 16 << 10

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
	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	accepted := make(chan net.Conn, 1)
	accepted <- conn

	dialer := new(
		http.Transport,
	) //nolint:forbidigo // Faults can't start HTTP/2 on an inherited socket.
	dialer.Protocols, dialer.DisableCompression = &protocols, true
	dialer.DialContext = func(context.Context, string, string) (net.Conn, error) {
		select {
		case conn := <-accepted:
			return conn, nil
		default:
			return nil, errDialed
		}
	}

	started, err := dialer.NewClientConn(ctx, "http", "proxy:80")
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
func (d doer) Do(request *http.Request) (*http.Response, error) { return d.conn.RoundTrip(request) }

func (o *orders) close() { _ = o.conn.Close() }

// messages asks for what the proxy has to say, until ctx ends.
func (o *orders) messages(ctx context.Context) (*inbox, error) {
	response, err := o.client.GetMessages(ctx)
	if err != nil || response == nil {
		return nil, fmt.Errorf("ask for the workload proxy's messages: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()

		return nil, errUnknown
	}

	received := &inbox{messages: make(chan workloads.ProxyMessage), err: nil}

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

// answer reads the proxy's answer to an order. into is nil for an order whose answer has no body.
func (o *orders) answer(
	ctx context.Context, response *http.Response, err error, into any,
) error {
	if err != nil || response == nil {
		return lost(ctx, err)
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer+1))
	if err != nil {
		return lost(ctx, err)
	}

	broken := errOversized

	if len(body) <= maxAnswer {
		broken = errUnknown

		switch {
		case response.StatusCode == http.StatusNoContent && into == nil:
			return nil
		case response.StatusCode == http.StatusOK && into != nil:
			if json.Unmarshal(body, into, json.RejectUnknownMembers(true)) == nil {
				return nil
			}
		case response.StatusCode == http.StatusBadGateway:
			refused, ok := refusal(body)
			if ok {
				return refused
			}
		}
	}

	select {
	case o.broken <- broken:
	default:
	}

	return fmt.Errorf("%w: %w", control.ErrSessionEnded, broken)
}

// words is the text of a refused order.
type words string

func (w words) Error() string { return string(w) }

// refusal is the error of an order that the proxy says didn't get done, as the control socket says it.
func refusal(body []byte) (error, bool) {
	var said api.Refusal

	err := json.Unmarshal(body, &said, json.RejectUnknownMembers(true))
	if err != nil || !said.Kind.Valid() || len(said.Reason) > workloads.MaxProxyReason ||
		len(said.Message) > workloads.MaxProxyProblem {
		return nil, false
	}

	return controlError(&workloads.GuestError{
		Kind: refusalKind(said.Kind), Reason: said.Reason, Err: words(said.Message),
	}), true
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
	response, err := o.client.CreateContainer(ctx, order(container))

	return o.answer(ctx, response, err, nil)
}

// order is a container as the API has it. It has no terminal and no input.
func order(container workloads.GuestContainer) api.Container {
	made := api.Container{
		Name: container.Name, Disk: container.Disk, Digest: container.Digest, User: container.User,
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
	response, err := o.client.StartContainer(ctx)

	return o.answer(ctx, response, err, nil)
}

func (o *orders) signal(ctx context.Context, signal string) error {
	response, err := o.client.SignalContainer(ctx, api.Signal{Signal: api.SignalSignal(signal)})

	return o.answer(ctx, response, err, nil)
}

func (o *orders) health(ctx context.Context) (workloads.GuestHealth, error) {
	var said api.Health

	response, err := o.client.GetHealth(ctx)

	err = o.answer(ctx, response, err, &said)

	return workloads.GuestHealth{
		Uptime:          time.Duration(said.UptimeMs) * time.Millisecond,
		ContainerdReady: said.ContainerdReady,
	}, err
}

// save shuts the guest down, and says whether it saved the workspace.
func (o *orders) save(ctx context.Context) (bool, error) {
	var said api.Saved

	response, err := o.client.SaveWorkspace(ctx)
	err = o.answer(ctx, response, err, &said)

	return said.Workspace, err
}
