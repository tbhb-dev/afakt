// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/server/common/authorization"
	"go.temporal.io/server/common/config"
	"go.temporal.io/server/common/dynamicconfig"
	"go.temporal.io/server/temporal"

	sdklog "go.temporal.io/sdk/log"
	serverlog "go.temporal.io/server/common/log"
)

const (
	// The fixed name of the namespace, so that workers still find it after a restart.
	namespace = "afakt"

	dialLimit = 10 * time.Second
)

// Server owns the embedded service and its client.
type Server struct {
	service temporal.Server
	conn    client.Client
	address string
	log     *slog.Logger
}

// Start runs Temporal on loopback, with the history in folder, or in memory without one.
// Its workers report version as their build. It reports to log.
func Start(ctx context.Context, version, folder string, log *slog.Logger) (*Server, error) {
	// Without a name, the first worker reads and hashes the whole program to make
	// one. Temporal has workers of its own, so the name has to come first.
	worker.SetBinaryChecksum(version)

	// A stop during the start is for the caller, which then stops in the usual way.
	ctx = context.WithoutCancel(ctx)

	database, err := history(ctx, folder)
	if err != nil {
		return nil, fmt.Errorf("history: %w", err)
	}

	ports, err := choosePorts(ctx, folder, log)
	if err != nil {
		return nil, fmt.Errorf("ports: %w", err)
	}

	server := &Server{service: nil, conn: nil, address: "", log: log}
	cfg, hosts := serverConfig(database, ports)
	server.address = cfg.PublicClient.HostPort

	server.service, err = temporal.NewServer(
		temporal.WithConfig(cfg),
		temporal.ForServices(temporal.DefaultServices),
		// Without it, the services find each other through a ring that remembers a
		// killed server, and a workflow waits most of a minute to go on.
		temporal.WithStaticHosts(hosts),
		temporal.WithLogger(serverlog.NewNoopLogger()),
		temporal.WithAuthorizer(authorization.NewNoopAuthorizer()),
		temporal.WithClaimMapper(func(*config.Config) authorization.ClaimMapper {
			return authorization.NewNoopClaimMapper()
		}),
		temporal.WithDynamicConfigClient(dynamicconfig.StaticClient{
			dynamicconfig.ForceSearchAttributesCacheRefreshOnRead.Key(): true,
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("set up: %w", err)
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

	server.conn, err = client.DialContext(dial, opts)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	return server, nil
}

// GetDefaultClient returns the client for the server's namespace.
//
//nolint:ireturn // The SDK's Client is an interface.
func (s *Server) GetDefaultClient() client.Client { return s.conn }

// GetDefaultNamespace returns the namespace that the server registered.
func (*Server) GetDefaultNamespace() string { return namespace }

// GetFrontendHostPort returns where the frontend listens.
func (s *Server) GetFrontendHostPort() string { return s.address }

// Stop closes the client and then the service, which takes a second or more.
func (s *Server) Stop() {
	s.conn.Close()

	err := s.service.Stop()
	// ast-grep-ignore: fault-handling-002 -- The process ends next, so the log is enough.
	if err != nil {
		s.log.Warn("Temporal didn't stop cleanly", "error", err)
	}
}
