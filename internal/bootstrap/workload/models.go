// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	app "go.tbhb.dev/afakt/internal/app/supervisor"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/driver/sockets"
	socketshost "go.tbhb.dev/afakt/internal/driver/sockets/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// The reasons not to use the server's socket. They go to the log, so none has
// the path.
var (
	errNoSocket = errors.New("link.sock or its folder is missing")
	errFolder   = errors.New("the folder of link.sock isn't this user's own with mode 0700")
	errSocket   = errors.New("link.sock isn't a socket of this user")
	errNoAnswer = errors.New("nothing answers on link.sock")
	errPeer     = errors.New("the program behind link.sock doesn't run as this user")
)

// newModelProxy returns the model proxy of a workload with an LLM profile, and the
// CA certificate that the guest has to trust, as PEM. The proxy sends the model
// requests to the server's socket at path, link.sock.
func newModelProxy(
	log *slog.Logger, workloadID, profile, path string, localTokenHosts ...string,
) (*llmproxy.Proxy, []byte, error) {
	return newServerSocket(log, path).proxy(workloadID, profile, localTokenHosts...)
}

// ConnectModel starts the workload's model proxy, and
// gives the container the proxy's name, its certificate and the variables.
func ConnectModel(
	workloadID string, model vmprovider.Model, config *supervisor.Config,
) (func(), error) {
	ref, err := llmprofile.ParseRef(model.Profile)
	if err != nil {
		return nil, fmt.Errorf("parse model profile: %w", err)
	}

	log, file, err := supervisor.NewModelLog(model.Log)
	if err != nil {
		return nil, errors.Join(err)
	}

	var localTokenHosts []string
	if ref.Provider == llmprofile.Agy {
		localTokenHosts = []string{network.AgyOAuthHost}
	}

	proxy, certificate, err := newModelProxy(
		log,
		workloadID,
		model.Profile,
		model.Socket,
		localTokenHosts...,
	)
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}

	supervisor.AllowModel(&config.Create, ref.Provider, certificate)

	var outside app.Dialer
	if config.Dial != nil {
		outside = outsideDialer(config.Dial)
	}

	config.Dial = guestDial(app.NewModelDialer(log, proxy, outside, localTokenHosts...))

	ctx, cancel := context.WithCancel(context.Background())

	var running sync.WaitGroup

	running.Go(func() { proxy.Run(ctx) })

	return func() {
		cancel()
		running.Wait()

		_ = file.Close()
	}, nil
}

// serverSocket is the socket on which the server takes model requests.
type serverSocket struct {
	log     *slog.Logger
	path    string
	uid     int // The user that the socket and the server have to belong to.
	peerUID func(fd uintptr) (int, error)

	mutex sync.Mutex
	last  error // How the last dial ended.
}

func newServerSocket(log *slog.Logger, path string) *serverSocket {
	//nolint:exhaustruct_v5 // No dial has ended yet.
	return &serverSocket{log: log, path: path, uid: os.Geteuid(), peerUID: socketshost.New().Peer}
}

func (s *serverSocket) proxy(
	workloadID, profile string,
	localTokenHosts ...string,
) (*llmproxy.Proxy, []byte, error) {
	authority, err := llmproxy.NewCA(localTokenHosts...)
	if err != nil {
		return nil, nil, fmt.Errorf("make the workload's CA: %w", err)
	}

	link := modelLink(s.dial, workloadID, profile, faults.LogReporter{Log: s.log})

	proxy, err := llmproxy.New(authority, link, localTokenHosts...)
	if err != nil {
		return nil, nil, fmt.Errorf("make the model proxy: %w", err)
	}

	return proxy, authority.CertificatePEM(), nil
}

func modelLink(
	dial llmlink.Dial, workloadID, profile string, reporter faults.Reporter,
) *llmlink.Client {
	return llmlink.New(dial, workloadID, profile, func(ctx context.Context) {
		reporter.Report(ctx, faults.Report{
			Fault:     faults.ServerHangs,
			Subject:   "afakt server",
			State:     faults.Unresolved,
			Since:     time.Now(),
			Tries:     1,
			Source:    "llmlink.send",
			LastError: "no answer to the model request",
		})
	})
}

// dial opens a connection to the server, and logs why it can't. The guest can
// cause any number of dials, so the same reason again isn't logged. A dial that
// fails after ctx has ended says nothing about the server.
func (s *serverSocket) dial(ctx context.Context) (net.Conn, error) {
	conn, err := s.connect(ctx)
	if err != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("connect to the server: %w", ctx.Err())
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	if err != nil && !errors.Is(err, s.last) {
		s.log.WarnContext(ctx, "model requests don't reach the server", "reason", err)
	}

	s.last = err

	return conn, err
}

// connect returns a connection only to a server that runs as the supervisor's own
// user, and sends nothing. It makes and changes no file.
func (s *serverSocket) connect(ctx context.Context) (net.Conn, error) {
	err := host.New().CheckOwnedDir(filepath.Dir(s.path))

	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, errNoSocket
	case err != nil:
		return nil, errFolder
	}

	owner, err := files.SocketOwner(s.path, host.Owner)

	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, errNoSocket
	case err != nil || owner != s.uid:
		return nil, errSocket
	}

	address := &net.UnixAddr{Name: s.path, Net: "unix"}

	//nolint:forbidigo // A socket on this computer. The dial has no limit, and goes on after its request ends.
	conn, err := new(net.Dialer).DialUnix(ctx, address.Net, nil, address)
	if err != nil {
		return nil, errNoAnswer
	}

	// The file at the path can change after the check of its owner.
	if sockets.CheckPeer(conn, s.uid, s.peerUID) != nil {
		_ = conn.Close()

		return nil, errPeer
	}

	return conn, nil
}
