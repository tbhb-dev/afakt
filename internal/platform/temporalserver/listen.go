// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"errors"
	"fmt"
	"strings"

	"go.temporal.io/server/common/authorization"
	"go.temporal.io/server/common/config"
	"go.temporal.io/server/common/dynamicconfig"
	"go.temporal.io/server/common/log/tag"
	"go.temporal.io/server/common/membership/static"
	"go.temporal.io/server/common/persistence/serialization"
	"go.temporal.io/server/common/pprof"
	"go.temporal.io/server/common/primitives"
	"go.temporal.io/server/common/resource"
	"go.temporal.io/server/temporal"
	"go.uber.org/fx"

	chasm "go.temporal.io/server/chasm"
	serverlog "go.temporal.io/server/common/log"
)

const (
	// How many times a start chooses ports, while one of them is taken.
	portTries = 3

	// What Temporal logs as fatal when it can't listen on a port.
	listenFailed = "Failed to start gRPC listener"
)

// listenError says which port Temporal couldn't have, and why.
type listenError string

func (e listenError) Error() string { return string(e) }

// quiet is a logger of Temporal without a With method, so that Temporal gives
// fatalLogger every tag of a fatal error.
type quiet interface {
	Debug(message string, tags ...tag.Tag)
	Info(message string, tags ...tag.Tag)
	Warn(message string, tags ...tag.Tag)
	Error(message string, tags ...tag.Tag)
	DPanic(message string, tags ...tag.Tag)
	Panic(message string, tags ...tag.Tag)
}

// fatalLogger ignores what Temporal logs, but panics when Temporal can't listen.
// Temporal expects Fatal to end the program then. If it returns, Temporal goes on with
// no listener, and crashes when it serves on that.
type fatalLogger struct{ quiet }

func (fatalLogger) Fatal(message string, tags ...tag.Tag) {
	if message != listenFailed {
		return
	}

	var report strings.Builder

	report.WriteString(message)

	for _, t := range tags {
		fmt.Fprintf(&report, ", %s: %v", t.Key(), t.Value())
	}

	panic(listenError(report.String()))
}

// setUp makes the Temporal of cfg, which opens its ports and doesn't start. It gives a
// [listenError] if a port is taken.
//
// Its fx options are [temporal.TopLevelModule] with the frontend's service last.
// Temporal opens the port of each service as it sets the service up, in the order of that
// list, and a panic ends that. So a setup that fails never holds the frontend's port, and
// the next try can have it again. Nothing can close the ports that it did open, which
// stay open, unused, while the process runs.
func (s *Server) setUp(
	cfg *config.Config, hosts map[primitives.ServiceName]static.Hosts,
) (err error) {
	// The panic of fatalLogger comes up through this goroutine.
	defer func() {
		if caught := recover(); caught != nil {
			failed, ok := caught.(listenError)
			if !ok {
				panic(caught)
			}

			err = failed
		}
	}()

	module := fx.Options(
		fx.Provide(
			temporal.NewServerFxImpl,
			temporal.ServerOptionsProvider,
			resource.ArchivalMetadataProvider,
			temporal.TaskCategoryRegistryProvider,
			temporal.HistoryServiceProvider,
			temporal.MatchingServiceProvider,
			temporal.InternalFrontendServiceProvider,
			temporal.WorkerServiceProvider,
			temporal.FrontendServiceProvider,
			temporal.ApplyClusterMetadataConfigProvider,
		),
		dynamicconfig.Module,
		pprof.Module,
		temporal.TraceExportModule,
		chasm.Module,
		serialization.Module,
		temporal.FxLogAdapter,
		fx.Invoke(temporal.ServerLifetimeHooks),
	)

	s.service, err = temporal.NewServerFx(module,
		temporal.WithConfig(cfg),
		temporal.ForServices(temporal.DefaultServices),
		// Without it, the services find each other through a ring that remembers a
		// killed server, and a workflow waits most of a minute to go on.
		temporal.WithStaticHosts(hosts),
		temporal.WithLogger(fatalLogger{serverlog.NewNoopLogger()}),
		temporal.WithAuthorizer(authorization.NewNoopAuthorizer()),
		temporal.WithClaimMapper(func(*config.Config) authorization.ClaimMapper {
			return authorization.NewNoopClaimMapper()
		}),
	)
	if err != nil {
		return fmt.Errorf("set up: %w", err)
	}

	return nil
}

// listen sets up a Temporal on the ports that choose gives. When another program takes
// one of them before Temporal opens it, listen asks for ports again.
func (s *Server) listen(database config.SQL, choose func() ([]int, error)) error {
	var failed listenError

	for range portTries {
		ports, err := choose()
		if err != nil {
			return fmt.Errorf("ports: %w", err)
		}

		cfg, hosts := serverConfig(database, ports)
		s.address = cfg.PublicClient.HostPort

		err = s.setUp(cfg, hosts)
		if !errors.As(err, &failed) {
			return err
		}
	}

	return fmt.Errorf("listen, tried %d times: %w", portTries, failed)
}
