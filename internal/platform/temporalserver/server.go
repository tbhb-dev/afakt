// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/server/temporal"

	sdklog "go.temporal.io/sdk/log"
)

const (
	// The fixed name of the namespace, so that workers still find it after a restart.
	namespace = "afakt-next"

	dialLimit = 10 * time.Second
)

// Server owns the embedded service and its client.
type Server struct {
	// Client is for the server's namespace. Stop closes it.
	Client client.Client

	service temporal.Server
	address string
	// history names the database of the history, and is empty for one in memory.
	history string
}

// Start runs Temporal on loopback, with its history in folder, or in memory without one.
// Its workers report version as their build. It reports to log.
func Start(ctx context.Context, version, folder string, log *slog.Logger) (*Server, error) {
	// Without a name, the first worker reads and hashes the whole program to make
	// one. Temporal has workers of its own, so the name has to come first.
	worker.SetBinaryChecksum(version)

	// A stop during the start is for the caller, which then stops in the usual way.
	ctx = context.WithoutCancel(ctx)

	return start(ctx, folder, func() ([]int, error) { return choosePorts(ctx, folder, log) })
}

// start runs Temporal on the ports that choose gives.
func start(
	ctx context.Context, folder string, choose func() ([]int, error),
) (*Server, error) {
	database, err := history(ctx, folder)
	if err != nil {
		return nil, fmt.Errorf("history: %w", err)
	}

	server := &Server{Client: nil, service: nil, address: "", history: ""}
	if folder != "" {
		server.history = database.DatabaseName
	}

	err = server.listen(database, choose)
	if err != nil {
		return nil, err
	}

	err = server.service.Start()
	if err != nil {
		return nil, fmt.Errorf("run: %w", err)
	}

	var opts client.Options

	opts.HostPort, opts.Namespace = server.address, namespace
	opts.Logger = sdklog.NewStructuredLogger(slog.New(slog.DiscardHandler))

	dial, cancel := context.WithTimeout(ctx, dialLimit)
	defer cancel()

	server.Client, err = client.DialContext(dial, opts)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("dial: %w", err), server.service.Stop())
	}

	return server, nil
}

// GetDefaultNamespace returns the namespace that the server registered.
func (*Server) GetDefaultNamespace() string { return namespace }

// GetFrontendHostPort returns where the frontend listens.
func (s *Server) GetFrontendHostPort() string { return s.address }

// Stop closes the client and then the service, which takes a second or more. It fails if
// a history in a folder isn't whole in its database file after that. Nothing of the
// history is lost then, because the rest is in the log beside the file.
func (s *Server) Stop() error {
	s.Client.Close()
	_ = s.service.Stop() // Temporal has no error to give here, and the process ends next.

	if s.history == "" {
		return nil
	}

	err := checkpoint(context.Background(), s.history)
	if err != nil {
		return fmt.Errorf("move Temporal's log into %s: %w", historyFile, err)
	}

	return nil
}
