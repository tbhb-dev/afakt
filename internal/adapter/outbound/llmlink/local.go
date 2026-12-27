// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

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

// NewLocal returns a client as [New] does, which sends the model requests to the
// server's socket at path, link.sock. It logs why the server can't be reached.
func NewLocal(log *slog.Logger, path, workloadID, profile string) *Client {
	return New(newServerSocket(log, path).dial, workloadID, profile,
		Timeout(faults.LogReporter{Log: log}))
}

// Timeout returns what tells reporter that the server didn't answer a request.
func Timeout(reporter faults.Reporter) func(context.Context) {
	return func(ctx context.Context) {
		reporter.Report(ctx, faults.Report{
			Fault:     faults.ServerHangs,
			Subject:   "afakt server",
			State:     faults.Unresolved,
			Since:     time.Now(),
			Tries:     1,
			Source:    "llmlink.send",
			LastError: "no answer to the model request",
		})
	}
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
	err := private(s.path, s.uid)
	if err != nil {
		return nil, err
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
