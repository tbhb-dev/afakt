// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"uuid"

	afapi "go.tbhb.dev/afakt/internal/httpapi/af"
	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	identityactions "go.tbhb.dev/afakt/internal/modules/identity/actions"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const afAPIListener = "af-api"

func newAFAPI(
	deps moduleDeps, signIns afapi.SignIns, records afAudit, trust authority,
) (*remoteAPI, error) {
	handler, err := afapi.NewHandler(afapi.Deps{
		Log: deps.log.With("api", "af"), SignIns: signIns, Authority: trust.issuer,
		Audit: records,
		Now:   deps.now,
	})
	if err != nil {
		return nil, fmt.Errorf("build af API: %w", err)
	}

	mux := new(remoteMux)
	handler.RegisterHTTP(mux)
	options := handler.Options()

	return &remoteAPI{
		mux: mux, caller: options.Caller, trust: trust, limits: options.BodyLimits,
		tls:       spiffe.AFAPIConfig(trust.current, trust.certificate),
		addresses: listenAt(deps.server.AFAPIAddresses, deps.server.AFAPIPort),
		portFlag:  afAPIPortFlag,
	}, nil
}

type afAudit struct {
	log   audit.Logger
	limit *refusalLimit
}

func (a afAudit) Access(
	ctx context.Context,
	signIn identity.AFCaller,
	route, address string,
) error {
	var record audit.Record

	record.Action, record.Actor = identityactions.AFRequest(), "operator"
	record.AFID, record.AFKind, record.Computer = signIn.ID, signIn.Kind, signIn.Computer
	record.Route, record.Address, record.Proof = route, address, "certificate"

	return a.Log(ctx, record)
}

func (a afAudit) Refused(ctx context.Context, refusal afapi.Refusal) error {
	var record audit.Record

	record.Action = identityactions.CertificateChecked()
	if refusal.Route == "POST /v1/auth/login" {
		record.Action = identityactions.AFSignedIn()
	}

	record.Rule, record.Address, record.Route = refusal.Rule, refusal.Address, refusal.Route

	id, err := uuid.Parse(refusal.AFID)
	if err == nil && id.String() == refusal.AFID {
		record.AFID = refusal.AFID
	}

	if len(refusal.Serial) <= maxSerial {
		record.Serial = refusal.Serial
	}

	return a.Log(ctx, record)
}

// Log groups repeat refusals from the same route, rule and address.
func (a afAudit) Log(ctx context.Context, record audit.Record) error {
	if record.Rule != "" {
		record.Count = a.limit.take(record.Route + " " + record.Rule + " " + record.Address)
		if record.Count == 0 {
			return nil
		}
	}

	return a.log.Log(ctx, record)
}

// afListener reports its own failures through readiness and the log.
type afListener struct {
	server *httpserver.Server
	log    *slog.Logger
	ready  atomic.Bool
}

func newAFListener(
	log *slog.Logger, api *remoteAPI, checks *health.Checklist, record *telemetry.HTTP,
) *afListener {
	if api == nil {
		return nil
	}

	listener := new(afListener)
	listener.log = log.With("listener", afAPIListener)
	listener.server = api.listener(listener.log, record)
	checks.Ready(afAPIListener, listener.healthy)

	return listener
}

func (l *afListener) Start(ctx context.Context) error {
	err := l.server.Start(ctx)
	if err != nil {
		return fmt.Errorf("open af API addresses: %w", err)
	}

	l.ready.Store(true)

	return nil
}

func (l *afListener) Run(ctx context.Context) error {
	if l == nil || !l.ready.Load() {
		return nil
	}

	err := l.server.Run(ctx)
	l.ready.Store(false)

	if err != nil {
		l.log.ErrorContext(ctx, "serve listener", "error", err)
	}

	return err
}

func (l *afListener) healthy(context.Context) bool { return l.ready.Load() }
