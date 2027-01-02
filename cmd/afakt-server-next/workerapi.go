// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The authenticated API listeners and their shared authority.

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	authapi "go.tbhb.dev/afakt/internal/httpapi/auth"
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
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const (
	workerAPIListener   = "worker-api"
	workloadAPIListener = "workload-api"
	// The most connections that have proven nothing yet, at each listener, and
	// the most bytes of a body at the workload API. The worker API's limits are
	// [workerapi.Limits]. RFC 0023, "Limits".
	remoteAPIUnproven = 64
	remoteAPIBody     = 64 << 10
	// workloadAPIIdle is how long the workload API keeps a connection without a
	// request, so that a proxy doesn't connect anew between an agent's requests.
	workloadAPIIdle = 2 * time.Minute
)

var (
	errNoWorkerLock = errors.New(
		"the worker API needs the lock on the database: " +
			"unset server.worker_api_origin and server.workload_api_origin",
	)
	errNoAFLock = errors.New(
		"the sign-in of af needs the lock on the database: unset server.af_api_origin",
	)
)

// remoteMux keeps the patterns registered through it.
type remoteMux struct {
	http.ServeMux

	patterns []string
}

func (m *remoteMux) Handle(pattern string, handler http.Handler) {
	m.ServeMux.Handle(pattern, handler)
	m.patterns = append(m.patterns, pattern)
}

func (m *remoteMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, http.HandlerFunc(handler))
}

// remoteAPI is what the server opens at an address of its own over TLS.
type remoteAPI struct {
	mux       *remoteMux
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
}

// listener builds the server of the API, over TLS.
func (r *remoteAPI) listener(log *slog.Logger, record *telemetry.HTTP) *httpserver.Server {
	return httpserver.New(log, &r.mux.ServeMux, httpserver.Options{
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
	})
}

// registerWorkerAPI adds the routes for worker tokens and for the sign-ins of af to the
// API socket, and with the two origins of the worker API and the workload API, builds
// those. With them, or with the origin of the af API, the authority starts before any
// listener. Without all three, the server never starts the authority, and reads or
// writes no key.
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
	signsAF := deps.server.AFAPIOrigin != ""

	if !deps.hold.Sole {
		// Without the lock on its database, a server has no workers and no sign-ins.
		return withoutLock(deps.server)
	}

	identityMod, identities, err := buildIdentityModule(deps, keys, auditLog)
	if err != nil {
		return err
	}

	trust := authority{issuer: identityMod.Issuer()}
	afRecords := afAudit{log: identities, limit: newRefusalLimit(deps.now)}
	signIns := identityMod.SignIns(afRecords)

	err = errors.Join(
		registerTokenRoutes(deps, records.Joins(), trust),
		registerAuthRoutes(deps, signIns, trust),
	)
	if err != nil || !open && !signsAF {
		return err
	}

	hooks.starts = append(hooks.starts, moduleStarter{
		start: func(ctx context.Context) error {
			return startFailure(identityMod.Start(ctx), deps.server)
		},
		stop: nil,
	})

	if signsAF {
		hooks.afAPI, err = newAFAPI(deps, signIns, afRecords, trust)
		if err != nil {
			return err
		}
	}

	if !open {
		return nil
	}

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

// withoutLock says which setting a server without the lock on its database can't start
// with, or nil.
func withoutLock(server serverSettings) error {
	switch {
	case server.WorkerAPIOrigin != "":
		return errNoWorkerLock
	case server.AFAPIOrigin != "":
		return errNoAFLock
	default:
		return nil
	}
}

// startFailure says what helps when the authority can't start, with the settings that
// have it start.
func startFailure(err error, server serverSettings) error {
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

	use := "the worker API (server.worker_api_origin)"
	unset := "server.worker_api_origin and server.workload_api_origin " +
		"to start without the worker API and the workload API"

	switch {
	case server.WorkerAPIOrigin == "":
		use = "af (server.af_api_origin)"
		unset = "server.af_api_origin to start without the sign-in of af"
	case server.AFAPIOrigin != "":
		unset = "server.worker_api_origin, server.workload_api_origin and " +
			"server.af_api_origin to start without the authority"
	}

	return fmt.Errorf("start the authority for %s: %w; %s, or unset %s", use, err, advice, unset)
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

// registerAuthRoutes adds the routes of the sign-ins of af to the API socket, and to
// no other mux.
func registerAuthRoutes(deps moduleDeps, signIns authapi.SignIns, trust authority) error {
	var paste func(secrets.Bytes, []byte) (string, error)
	if origin := deps.server.AFAPIOrigin; origin != "" {
		paste = trust.paste(identity.AFJoinPrefix, origin)
	}

	handler, err := authapi.New(authapi.Deps{
		Log: deps.log.With("api", "auth"), SignIns: signIns, Authority: trust, Paste: paste,
	})
	if err != nil {
		return fmt.Errorf("build auth routes: %w", err)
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

	mux := new(remoteMux)
	handler.RegisterHTTP(&mux.ServeMux)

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

	mux := new(remoteMux)
	handler.RegisterHTTP(&mux.ServeMux)

	// The route for models has the gateway's own limits, and every other route the
	// ones of the RFC.
	limits := make(map[string]int64)

	for pattern := range workloadapi.Routes() {
		limits[pattern] = remoteAPIBody
	}

	limits[workloadapi.ModelRoute] = httpserver.NoLimit

	return &remoteAPI{
		mux:       mux,
		caller:    handler.Caller,
		trust:     trust,
		tls:       spiffe.WorkloadAPIConfig(trust.certificate),
		addresses: listenAt(deps.server.WorkloadAPIAddresses, deps.server.WorkloadAPIPort),
		portFlag:  workloadAPIPortFlag,
		limits:    limits,
		streams:   []string{workloadapi.ModelRoute},
		idle:      workloadAPIIdle,
	}, nil
}
