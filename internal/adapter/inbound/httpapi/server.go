// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	app "go.tbhb.dev/afakt/internal/app/agent"
	"go.tbhb.dev/afakt/internal/app/workload/content"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/signals"
	"go.tbhb.dev/afakt/internal/driver/sockets"
	"go.tbhb.dev/afakt/internal/support/health"
	"go.tbhb.dev/afakt/internal/support/privatefolder"
)

const (
	socketCheck  = "socket" // The name in /readyz of the check that watches the API's socket.
	fileInterval = 15 * time.Second
)

// Files watches the files that a server needs in place. serverfiles.Files implements it.
type Files interface {
	// Add takes the file that's at path now as the server's own.
	Add(check, path string) error
	// Present says whether each file of these checks is there and still the server's own.
	// It's false once service ends.
	Present(service context.Context, checks ...string) bool
	// Watch looks at every file each interval until service ends.
	Watch(service context.Context, interval time.Duration)
}

// Server is the API with everything behind it. Only Socket, Runtime, Workers, Pull, OpenPart,
// Content, WebhookAddress, and the web UI's two fields can be empty.
type Server struct {
	Version, Project string

	Host    string
	Port    uint16
	Socket  string // The path of the Unix socket, which most routes need.
	Runtime string // The folder for afakt's own sockets.

	Secrets  SecretService
	Creator  SecretCreator
	Profiles LLMProfileService
	Workers  WorkerService // Nil without the lock on the database.
	Launches app.Service
	// Webhook alone answers at WebhookAddress, a host:port pair.
	Webhook        http.Handler
	WebhookAddress string
	// Web alone answers at WebAddresses, the web UI's host:port pairs.
	Web          http.Handler
	WebAddresses []string
	Pull         func(ctx context.Context, reference string) (digest string, err error)
	// OpenPart opens a file of an image that Pull has checked. It's empty when Pull is.
	OpenPart func(digest string) (workload.ImagePart, error)

	// Content stores the inputs and outputs of workloads.
	Content *content.Service

	ReadWorkload interface {
		Record(ctx context.Context, projectID, id string) (workload.Record, error)
		Start(ctx context.Context, projectID, workloadID, id string) (workload.Start, error)
	}

	// Stops records that somebody wants a start to stop.
	Stops interface {
		StopStart(ctx context.Context, projectID, workloadID, startID string,
			grace time.Duration) error
	}

	Requests *Requests
	Checks   health.Checks
	Files    Files
}

// Serve answers on the TCP address, the socket, the web UI's addresses, and the webhook's
// address until ctx ends.
// After SIGHUP, it ends at the first moment without a counted request.
func (s *Server) Serve(ctx context.Context, log *slog.Logger) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Until stop, more such signals do nothing.
	hangup, stop, heard := signals.Driver{}.Hangup(ctx)
	defer stop()

	// Started with nohup, the server outlives its terminal.
	if heard {
		// Once ctx has ended by itself, this changes nothing.
		context.AfterFunc(hangup, func() { s.Requests.Drain(cancel) })
	}

	// It uses the context of the service, because a server that stops deletes its socket,
	// and that's no loss.
	s.Checks.Enable(socketCheck, s.Socket != "", func(context.Context) bool {
		return s.Files.Present(ctx, socketCheck)
	})

	handler, err := s.routes(ctx, log)
	if err != nil {
		return err
	}

	listeners, err := s.listen(ctx, log)
	if err != nil {
		return err
	}

	web, err := listenOn(ctx, new(net.ListenConfig).Listen, s.WebAddresses,
		"server.web_addresses and server.web_port", listeners)
	if err != nil {
		return err
	}

	var addresses []string
	if s.WebhookAddress != "" {
		addresses = []string{s.WebhookAddress}
	}

	webhooks, err := listenOn(ctx, listenUnanswered, addresses,
		"server.webhook_address and server.webhook_port", append(listeners, web...))
	if err != nil {
		return err
	}

	return s.serveAll(ctx, log, listeners, handler, web, webhooks...)
}

func (s *Server) routes(ctx context.Context, log *slog.Logger) (http.Handler, error) {
	mux, uid := http.NewServeMux(), os.Geteuid()

	RegisterAPI(ctx, mux, s.Checks)
	RegisterSecrets(mux, log, s.Secrets, uid)
	RegisterWorkers(mux, log, s.Workers, uid)

	err := errors.Join(
		RegisterNewSecret(ctx, mux, log, s.Creator, s.Project, uid),
		RegisterLLMProfiles(ctx, mux, log, s.Project, s.Profiles, uid),
		s.registerWorkloads(mux, log, uid),
		RegisterAgentLaunches(mux, log, s.Launches, uid),
	)
	if s.Pull != nil {
		err = errors.Join(err, RegisterImagePulls(ctx, mux, log, s.Pull, uid))
	}

	if s.Content != nil {
		s.registerContent(mux, log, uid)
	}

	// The status route has its own mux, because its requests don't count.
	status, routes := http.NewServeMux(), http.NewServeMux()
	RegisterStatus(status, log, s.Version, s.Requests, uid)
	routes.Handle("/api/v1/server", status)
	routes.Handle("/", s.Requests.Count(mux))

	return routes, err
}

// listen opens both listeners or none. It adds the socket to the server's files, because
// someone can delete it while the server runs.
func (s *Server) listen(ctx context.Context, log *slog.Logger) ([]net.Listener, error) {
	err := s.prepareFolder(ctx, log)
	if err != nil {
		return nil, err
	}

	var lc net.ListenConfig

	address := net.JoinHostPort(s.Host, strconv.Itoa(int(s.Port)))

	tcp, err := lc.Listen(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w; if the port is taken, choose another with --port",
			address, err)
	}

	listeners := []net.Listener{tcp}
	if s.Socket == "" {
		return listeners, nil
	}

	socket, err := sockets.Listen(ctx, s.Socket)
	if err == nil {
		listeners = append(listeners, socket)
		err = s.Files.Add(socketCheck, s.Socket)
	}

	if err != nil {
		for _, opened := range listeners {
			err = errors.Join(err, opened.Close())
		}

		return nil, fmt.Errorf("listen on %s: %w", s.Socket, explain(err))
	}

	return listeners, nil
}

// listenOn has listen open a listener on each of addresses, which settings name. If one
// fails, it closes them and opened.
func listenOn(
	ctx context.Context, listen func(context.Context, string, string) (net.Listener, error),
	addresses []string, settings string, opened []net.Listener,
) ([]net.Listener, error) {
	listeners := make([]net.Listener, 0, len(addresses))
	for _, address := range addresses {
		listener, err := listen(ctx, "tcp", address)
		if err != nil {
			err = fmt.Errorf("listen on %s of %s: %w", address, settings, err)

			for _, other := range append(opened, listeners...) {
				err = errors.Join(err, other.Close())
			}

			return nil, err
		}

		listeners = append(listeners, listener)
	}

	return listeners, nil
}

// explain adds what a socket that the server can't take means to the person who starts it.
func explain(err error) error {
	switch {
	case errors.Is(err, sockets.ErrInUse):
		return fmt.Errorf("%w: %w", ownership.ErrServerRunning, err)
	case errors.Is(err, sockets.ErrKept):
		return fmt.Errorf("%w: check that no server uses it, then delete it", err)
	default:
		return err
	}
}

// prepareFolder makes afakt's own folder private when the socket is in it. It leaves any
// other folder alone, such as /tmp.
func (s *Server) prepareFolder(ctx context.Context, log *slog.Logger) error {
	if s.Socket == "" || filepath.Dir(s.Socket) != filepath.Clean(s.Runtime) {
		return nil
	}

	return privatefolder.Prepare(ctx, log, s.Runtime, "socket")
}

// serveAll ends every listener when the first one ends.
func (s *Server) serveAll(
	ctx context.Context, log *slog.Logger, listeners []net.Listener, handler http.Handler,
	web []net.Listener, webhooks ...net.Listener,
) error {
	var watching sync.WaitGroup
	defer watching.Wait() // After cancel, so that it logs nothing after the server's end.

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	watching.Go(func() { s.Files.Watch(ctx, fileInterval) })

	done := make(chan error, len(listeners)+len(web)+len(webhooks))
	for _, listener := range listeners {
		go func() { done <- ServeListener(ctx, log, listener, handler, s.Checks) }()
	}

	for _, listener := range web {
		go func() { done <- health.Run(ctx, log, listener, health.Server(s.Web), "listening for the web UI") }()
	}

	for _, listener := range webhooks {
		go func() { done <- serveWebhooks(ctx, log, listener, s.Requests.Count(s.Webhook)) }()
	}

	var result error
	for range cap(done) {
		result = errors.Join(result, <-done)

		cancel()
	}

	return result
}
