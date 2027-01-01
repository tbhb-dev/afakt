// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The worker API and the workload API: the authority, the worker API's routes and
// the ones for worker tokens, and what they call of the modules.

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	workerapi "go.tbhb.dev/afakt/internal/httpapi/worker"
	workersapi "go.tbhb.dev/afakt/internal/httpapi/workers"
	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/audit"
	auditserver "go.tbhb.dev/afakt/internal/modules/audit/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/identity"
	identityactions "go.tbhb.dev/afakt/internal/modules/identity/actions"
	identityserver "go.tbhb.dev/afakt/internal/modules/identity/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/agentheader"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const (
	workerAPIListener   = "worker-api"
	workloadAPIListener = "workload-api"
	// The most connections that have proven nothing yet, at each of the two, and
	// the most bytes of a body at the workload API. The worker API's limits are
	// [workerapi.Limits]. RFC 0023, "Limits".
	remoteAPIUnproven = 64
	remoteAPIBody     = 64 << 10
	// workloadAPIIdle is how long the workload API keeps a connection without a
	// request, so that a proxy doesn't connect anew between an agent's requests.
	workloadAPIIdle = 2 * time.Minute
)

var errNoWorkerLock = errors.New(
	"the worker API needs the lock on the database: " +
		"unset server.worker_api_origin and server.workload_api_origin",
)

// remoteAPI is what the server opens at an address of its own, over TLS: the worker
// API or the workload API.
type remoteAPI struct {
	mux       *http.ServeMux
	caller    func(*http.Request) (httpserver.Caller, error)
	trust     authority   // Signs for the API's routes.
	tls       *tls.Config // What the listener shows, and asks of a caller.
	addresses []string
	portFlag  string
	limits    map[string]int64 // The most bytes of each route's body, by its pattern.
	// streams are the routes that read and answer without a time limit, and
	// uncounted those of them that don't delay the end.
	streams   []string //exhaustruct:optional
	uncounted []string //exhaustruct:optional
	// frequent are the routes that a worker polls.
	frequent []string //exhaustruct:optional
	// idle is how long a connection stays without a request, or zero for the
	// server's own limit.
	idle time.Duration //exhaustruct:optional
	// agentSource assigns the source of the request claims on this listener.
	agentSource agentheader.Source //exhaustruct:optional
}

// listener builds the server of the API, over TLS.
func (r *remoteAPI) listener(log *slog.Logger, record *telemetry.HTTP) *httpserver.Server {
	return httpserver.New(log, r.mux, httpserver.Options{
		Addresses:   r.addresses,
		PortAdvice:  "choose another with --" + r.portFlag,
		TLS:         r.tls,
		Caller:      r.caller,
		MaxUnproven: remoteAPIUnproven,
		BodyLimits:  r.limits,
		Streams:     r.streams,
		Uncounted:   r.uncounted,
		Record:      record,
		Frequent:    r.frequent,
		IdleTimeout: r.idle,
		AgentSource: r.agentSource,
	})
}

// registerWorkerAPI adds the routes for worker tokens to the API socket, and with the
// two origins, builds the worker API and the workload API, and has the authority start
// before any listener. Without them, the server never starts the authority, and reads
// or writes no key.
func registerWorkerAPI(
	deps moduleDeps,
	keys secrets.ServerKeys,
	records *workloadsserver.Module,
	gateway workloadapi.Models,
	auditLog *auditserver.Module,
	workers audit.Logger,
	hooks *moduleHooks,
) error {
	open := deps.server.WorkerAPIOrigin != ""

	if !deps.hold.Sole {
		if open {
			return errNoWorkerLock
		}

		return nil // Without the lock on its database, a server has no workers.
	}

	identityMod, identities, err := buildIdentityModule(deps, keys, auditLog)
	if err != nil {
		return err
	}

	trust := authority{issuer: identityMod.Issuer()}

	err = registerTokenRoutes(deps, records.Joins(), trust)
	if err != nil || !open {
		return err
	}

	hooks.starts = append(hooks.starts, moduleStarter{
		start: func(ctx context.Context) error {
			return startFailure(identityMod.Start(ctx))
		},
		stop: nil,
	})

	hooks.workerAPI, err = newWorkerAPI(deps, records, identities, workers, trust)
	if err != nil {
		return err
	}

	hooks.workloadAPI, err = newWorkloadAPI(deps, records, gateway, trust)

	return err
}

// buildIdentityModule builds the module of identity, and what records its actions.
func buildIdentityModule(
	deps moduleDeps, keys secrets.ServerKeys, auditLog *auditserver.Module,
) (*identityserver.Module, *audit.ActionLogger, error) {
	identityMod, err := identityserver.New(identityserver.Deps{
		Config:       identity.Config{TrustDomain: deps.server.TrustDomain},
		DB:           deps.db.For("identity"),
		DeploymentID: deps.db.DeploymentID,
		Keys:         keys,
		Hold:         deps.hold,
		Log:          deps.log.With("module", "identity"),
		Now:          deps.now,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("build identity module: %w", err)
	}

	identities, err := auditLog.Logger(identityactions.All()...)
	if err != nil {
		return nil, nil, fmt.Errorf("build identity module: %w", err)
	}

	return identityMod, identities, nil
}

// startFailure says what helps when the authority can't start.
func startFailure(err error) error {
	var advice string

	switch {
	case err == nil:
		return nil
	case errors.Is(err, identity.ErrNoKeyStore):
		advice = "set --secrets-key-file or " + secretKeyFileEnv
	case errors.Is(err, identity.ErrKeyLocked):
		advice = "unlock the keychain, then start the server again"
	case errors.Is(err, identity.ErrTrustDomain):
		advice = "set server.trust_domain to the database's name, or unset it"
	case errors.Is(err, identity.ErrKeyMissing), errors.Is(err, identity.ErrKeyBroken):
		advice = "start with the secret store and the key file that the server had before"
	default:
		advice = "check the server's secret store"
	}

	return fmt.Errorf("start the authority for the worker API (server.worker_api_origin): "+
		"%w; %s, or unset server.worker_api_origin and server.workload_api_origin "+
		"to start without the worker API and the workload API",
		err, advice)
}

func registerTokenRoutes(deps moduleDeps, joins workerJoins, trust authority) error {
	origin := deps.server.WorkerAPIOrigin

	handler, err := workersapi.NewTokenHandler(workersapi.TokenDeps{
		Log:       deps.log.With("api", "workers"),
		Tokens:    workerTokens{joins: joins, open: origin != ""},
		Authority: trust,
		Paste:     trust.paste(workloads.WorkerJoinPrefix, origin),
	})
	if err != nil {
		return fmt.Errorf("build worker token routes: %w", err)
	}

	handler.RegisterHTTP(deps.apiMux)

	return nil
}

// newWorkerAPI builds the routes of the worker API, with their proofs, and what TLS
// shows.
func newWorkerAPI(
	deps moduleDeps,
	records *workloadsserver.Module,
	identities, workers audit.Logger,
	trust authority,
) (*remoteAPI, error) {
	log := deps.log.With("api", "worker")

	handler, err := workerapi.NewHandler(workerapi.Deps{
		Workloads: workerReports{Module: records},
		Patches:   records,
		Log:       log,
		Join: &workerapi.Join{
			Records:   workerRecords{joins: records.Joins()},
			Authority: trust,
			Proofs:    proofs{authority: trust},
			Audit: &workerAudit{
				identities: identities, workers: workers,
				limit: newRefusalLimit(deps.now),
			},
			Instances:         records.Claims(),
			WorkloadAPIOrigin: deps.server.WorkloadAPIOrigin,
			VouchClock:        deps.vouchClock,
			Now:               deps.now,
			Version:           deps.version,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("build worker API: %w", err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	return &remoteAPI{
		mux:       mux,
		caller:    handler.Caller,
		trust:     trust,
		tls:       spiffe.WorkerAPIConfig(trust.current, trust.certificate),
		addresses: listenAt(deps.server.WorkerAPIAddresses, deps.server.WorkerAPIPort),
		portFlag:  workerAPIPortFlag,
		limits:    workerapi.Limits(),
		streams:   []string{workerapi.ReportRoute, workerapi.ImageFileRoute},
		uncounted: []string{workerapi.ReportRoute, workerapi.ImageFileRoute},
		frequent:  []string{workerapi.ReportRoute},
	}, nil
}

// newWorkloadAPI builds the routes of the workload API, with their one check of a
// caller. It never requests a certificate.
func newWorkloadAPI(
	deps moduleDeps, records *workloadsserver.Module, gateway workloadapi.Models,
	trust authority,
) (*remoteAPI, error) {
	handler, err := workloadapi.New(workloadapi.Deps{
		Log: deps.log.With("api", "workload"),
		API: &workloadapi.API{
			Proofs:     workloadProofs{authority: trust},
			Instances:  records.Claims(),
			Requests:   records,
			Models:     gateway,
			Authority:  trust,
			VouchClock: deps.vouchClock,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("build workload API: %w", err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	// The route for models has the gateway's own limits, and every other route the
	// ones of the RFC.
	limits := make(map[string]int64)

	for pattern := range workloadapi.Routes() {
		limits[pattern] = remoteAPIBody
	}

	limits[workloadapi.ModelRoute] = httpserver.NoLimit

	return &remoteAPI{
		mux:         mux,
		caller:      handler.Caller,
		trust:       trust,
		tls:         spiffe.WorkloadAPIConfig(trust.certificate),
		addresses:   listenAt(deps.server.WorkloadAPIAddresses, deps.server.WorkloadAPIPort),
		portFlag:    workloadAPIPortFlag,
		limits:      limits,
		streams:     []string{workloadapi.ModelRoute},
		idle:        workloadAPIIdle,
		agentSource: agentheader.Guest,
	}, nil
}
