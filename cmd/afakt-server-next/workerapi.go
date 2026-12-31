// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The worker API: the authority, the routes to join and for worker tokens, and what
// they call of the modules.

package main

import (
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	workerapi "go.tbhb.dev/afakt/internal/httpapi/worker"
	workersapi "go.tbhb.dev/afakt/internal/httpapi/workers"
	"go.tbhb.dev/afakt/internal/modules/audit"
	auditserver "go.tbhb.dev/afakt/internal/modules/audit/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/identity"
	identityactions "go.tbhb.dev/afakt/internal/modules/identity/actions"
	identityserver "go.tbhb.dev/afakt/internal/modules/identity/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	workerAPIListener = "worker-api"
	// The most connections that have proven nothing yet, and the most bytes of a
	// body. RFC 0023, "Limits".
	workerAPIUnproven = 64
	workerAPIBody     = 64 << 10

	pastedPrefix = "afakt_wt_"
)

var errNoWorkerLock = errors.New(
	"the worker API needs the lock on the database: unset server.worker_api_origin")

// workerAPI is what the server opens at the address for workers.
type workerAPI struct {
	mux       *http.ServeMux
	caller    func(*http.Request) (httpserver.Caller, error)
	trust     authority // What TLS shows, and checks a caller's certificate with.
	addresses []string
}

// listener builds the server of the worker API, over TLS.
func (w *workerAPI) listener(log *slog.Logger) *httpserver.Server {
	return httpserver.New(log, w.mux, httpserver.Options{
		Addresses:   w.addresses,
		PortAdvice:  "choose another with --" + workerAPIPortFlag,
		TLS:         spiffe.WorkerAPIConfig(w.trust.current, w.trust.certificate),
		Caller:      w.caller,
		MaxUnproven: workerAPIUnproven,
		BodyLimits: map[string]int64{
			"POST /v1/join":  workerAPIBody,
			"POST /v1/token": workerAPIBody,
			"GET /v1/whoami": workerAPIBody,
		},
	})
}

// registerWorkerAPI adds the routes for worker tokens to the API socket, and with an
// origin, builds the worker API and has the authority start before any listener.
// Without one, the server never starts the authority, and reads or writes no key.
func registerWorkerAPI(
	deps moduleDeps,
	keys secrets.ServerKeys,
	records *workloadsserver.Module,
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
		return fmt.Errorf("build identity module: %w", err)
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

	hooks.workerAPI, err = newWorkerAPI(deps, records, auditLog, workers, trust)

	return err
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
		"%w; %s, or unset server.worker_api_origin to start without the worker API",
		err, advice)
}

func registerTokenRoutes(deps moduleDeps, joins workerJoins, trust authority) error {
	origin := deps.server.WorkerAPIOrigin

	handler, err := workersapi.NewTokenHandler(workersapi.TokenDeps{
		Log:       deps.log.With("api", "workers"),
		Tokens:    workerTokens{joins: joins, open: origin != ""},
		Authority: trust,
		Paste:     trust.paste(origin),
	})
	if err != nil {
		return fmt.Errorf("build worker token routes: %w", err)
	}

	handler.RegisterHTTP(deps.apiMux)

	return nil
}

// newWorkerAPI builds the routes to join, with their proofs, and what TLS shows.
func newWorkerAPI(
	deps moduleDeps,
	records *workloadsserver.Module,
	auditLog *auditserver.Module,
	workers audit.Logger,
	trust authority,
) (*workerAPI, error) {
	identities, err := auditLog.Logger(identityactions.All()...)
	if err != nil {
		return nil, fmt.Errorf("build worker API: %w", err)
	}

	log := deps.log.With("api", "worker")

	handler, err := workerapi.NewHandler(workerapi.Deps{
		Workloads: workerReports{Module: records},
		Log:       log,
		Join: &workerapi.Join{
			Records:   workerRecords{joins: records.Joins()},
			Authority: trust,
			Proofs:    proofs{authority: trust},
			Audit: &workerAudit{
				identities: identities, workers: workers, log: log,
				limit: newRefusalLimit(deps.now),
			},
			Now:     deps.now,
			Version: deps.version,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("build worker API: %w", err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	addresses := make([]string, 0, len(deps.server.WorkerAPIAddresses))
	for _, address := range deps.server.WorkerAPIAddresses {
		addresses = append(addresses,
			net.JoinHostPort(address, strconv.Itoa(int(deps.server.WorkerAPIPort))))
	}

	return &workerAPI{
		mux:       mux,
		caller:    handler.Caller,
		trust:     trust,
		addresses: addresses,
	}, nil
}

// issuer is what the server calls of the module of identity.
type issuer interface {
	Bundle() (identity.Bundle, error)
	ServerCertificate(ctx context.Context) (*tls.Certificate, error)
	WorkerCertificate(
		ctx context.Context, workerID string, request secrets.Bytes,
	) (*x509.Certificate, error)
	CheckWorkerCertificate(
		ctx context.Context, workerID string, presented *x509.Certificate,
	) error
	JoinToken(ctx context.Context, workerTokenID string) (identity.Token, error)
	TokenKeys(ctx context.Context) (map[string]crypto.PublicKey, error)
}

// authority is the module of identity as the routes call it.
type authority struct{ issuer issuer }

// WorkerCertificate signs and lists a worker's certificate.
func (a authority) WorkerCertificate(
	ctx context.Context, workerID string, request secrets.Bytes,
) (*x509.Certificate, error) {
	return a.issuer.WorkerCertificate(ctx, workerID, request)
}

// JoinToken signs the join token of a worker token.
func (a authority) JoinToken(ctx context.Context, tokenID string) (identity.Token, error) {
	return a.issuer.JoinToken(ctx, tokenID)
}

// TrustBundle returns the bundle in the SPIFFE format.
func (a authority) TrustBundle(context.Context) ([]byte, error) {
	bundle, err := a.bundle()
	if err != nil {
		return nil, err
	}

	return bundle.Marshal()
}

// bundle is the present trust bundle, as the checks take it.
func (a authority) bundle() (spiffe.Bundle, error) {
	var none spiffe.Bundle

	kept, err := a.issuer.Bundle()
	if err != nil {
		return none, fmt.Errorf("read the trust bundle: %w", err)
	}

	domain, err := spiffe.ParseTrustDomain(kept.TrustDomain)
	if err != nil {
		return none, fmt.Errorf("read the trust bundle: %w", err)
	}

	return spiffe.NewBundle(domain, kept.Sequence, kept.Authorities...)
}

// certificate is the server's own, for a handshake.
func (a authority) certificate() (*tls.Certificate, error) {
	ctx, cancel := context.WithTimeout(context.Background(), httpserver.Timeout)
	defer cancel()

	return a.issuer.ServerCertificate(ctx)
}

// current is the bundle for a handshake. The listener opens after the authority has
// started, so there's always one then, and an empty one would refuse every peer.
func (a authority) current() spiffe.Bundle {
	bundle, _ := a.bundle()

	return bundle
}

// paste writes the string that a person pastes on the worker's computer.
func (a authority) paste(origin string) func(secrets.Bytes, []byte) (string, error) {
	return func(joinToken secrets.Bytes, trustBundle []byte) (string, error) {
		bundle, err := a.bundle()
		if err != nil {
			return "", err
		}

		data, err := json.Marshal(struct {
			Address     string          `json:"address"`
			TrustDomain string          `json:"trustDomain"`
			TrustBundle json.RawMessage `json:"trustBundle"`
			JoinToken   string          `json:"joinToken"`
		}{origin, bundle.TrustDomain().String(), trustBundle, string(joinToken.Reveal())})
		if err != nil {
			return "", fmt.Errorf("write the string to paste: %w", err)
		}

		return pastedPrefix + base64.RawURLEncoding.EncodeToString(data), nil
	}
}

// proofs are the checks of internal/platform/spiffe, with the authority's keys and its
// list of certificates.
type proofs struct{ authority authority }

// Certificate checks what the handshake hasn't: the certificate's end and ID at this
// request, and the list. The handshake has checked the authority's signature.
func (p proofs) Certificate(
	ctx context.Context, chain []*x509.Certificate, now time.Time,
) (string, error) {
	bundle, err := p.authority.bundle()
	if err != nil {
		return "", err
	}

	var connection tls.ConnectionState

	connection.PeerCertificates = chain

	worker, err := spiffe.WorkerAtRequest(&connection, bundle.TrustDomain(), now)
	if err != nil {
		return "", proofError(err)
	}

	err = p.authority.issuer.CheckWorkerCertificate(ctx, worker.Part(), chain[0])
	if errors.Is(err, identity.ErrCertificateUnknown) {
		return "", &workerapi.RefusalError{
			Rule: workerapi.RuleNotIssued, WorkerID: worker.Part(),
			Serial: chain[0].SerialNumber.Text(16),
		}
	}

	if err != nil {
		return "", err
	}

	return worker.Part(), nil
}

// JoinToken checks a join token, and returns the ID of its worker token.
func (p proofs) JoinToken(ctx context.Context, token string, _ time.Time) (string, error) {
	bundle, err := p.authority.bundle()
	if err != nil {
		return "", err
	}

	keys, err := p.authority.issuer.TokenKeys(ctx)
	if err != nil {
		return "", fmt.Errorf("read the token keys: %w", err)
	}

	// The check of the token reads the computer's clock, as the library does.
	checked, err := spiffe.CheckJoinToken(
		spiffe.NewSecret("Bearer "+token), bundle.TrustDomain(),
		func(keyID string) (crypto.PublicKey, bool) {
			key, found := keys[keyID]

			return key, found
		},
	)
	if err != nil {
		return "", proofError(err)
	}

	return checked.Subject.Part(), nil
}

// JoinStatement checks the statement of a join.
func (p proofs) JoinStatement(
	_ context.Context, statement, tokenID string, lastingKey crypto.PublicKey,
	certificateRequest secrets.Bytes, now time.Time,
) error {
	bundle, err := p.authority.bundle()
	if err != nil {
		return err
	}

	var token spiffe.JoinToken

	token.Subject, err = spiffe.WorkerTokenID(bundle.TrustDomain(), tokenID)
	if err != nil {
		return fmt.Errorf("name the worker token: %w", err)
	}

	err = spiffe.CheckJoinStatement(spiffe.NewSecret(statement), token, lastingKey,
		spiffe.NewSecret(string(certificateRequest.Reveal())), now)
	if err != nil {
		return proofError(err)
	}

	return nil
}

// Statement checks the statement of a renewal, and returns its worker.
func (p proofs) Statement(
	_ context.Context, statement string, certificateRequest secrets.Bytes, now time.Time,
	lastingKey func(workerID string) (crypto.PublicKey, error),
) (string, error) {
	bundle, err := p.authority.bundle()
	if err != nil {
		return "", err
	}

	worker, err := spiffe.CheckRenewalStatement(
		spiffe.NewSecret("Bearer "+statement), bundle.TrustDomain(),
		func(id spiffe.ID) (crypto.PublicKey, error) { return lastingKey(id.Part()) },
		spiffe.NewSecret(string(certificateRequest.Reveal())), now,
	)
	if err != nil {
		return "", proofError(err)
	}

	return worker.Part(), nil
}

// ruleName writes the name of a check in the words that an audit record keeps.
var ruleName = strings.NewReplacer(",", "", " ", "-", "_", "-")

// proofError makes a refusal of the checks one of the routes, which keeps its rule.
func proofError(err error) error {
	if refused, ok := errors.AsType[*spiffe.RefusalError](err); ok {
		return &workerapi.RefusalError{
			Rule: ruleName.Replace(string(refused.Check)), WorkerID: "", Serial: "",
		}
	}

	return err
}

// workerJoins is what the server calls of the module of workloads for worker tokens
// and joins.
type workerJoins interface {
	Join(
		ctx context.Context, join workloads.Join, address string,
	) (workloads.WorkerRecord, error)
	Worker(ctx context.Context, workerID string) (workloads.WorkerRecord, error)
	StoredKey(ctx context.Context, workerID string) ([]byte, error)
	CreateToken(ctx context.Context, actor string) (workloads.WorkerToken, error)
	ListTokens(ctx context.Context) ([]workloads.WorkerToken, error)
	DeleteToken(ctx context.Context, actor, tokenID string) error
}

// workerRecords are the records of workers as the routes to join call them.
type workerRecords struct{ joins workerJoins }

// Join uses the token up and creates the worker.
func (r workerRecords) Join(
	ctx context.Context, joining workerapi.Joining,
) (workloads.WorkerRecord, error) {
	var none workloads.WorkerRecord

	key, err := x509.ParsePKIXPublicKey(joining.LastingKey)
	if err != nil {
		return none, fmt.Errorf("read the lasting key: %w", err)
	}

	record, err := r.joins.Join(ctx, workloads.Join{
		TokenID: joining.TokenID, LastingKey: key, Name: joining.Name,
		Version: joining.Version, OS: joining.OS, Architecture: joining.Architecture,
		Hypervisor: joining.Hypervisor,
	}, joining.Address)

	switch {
	case errors.Is(err, workloads.ErrWorkerTokenRefused):
		return none, fmt.Errorf("%w: %w", workerapi.ErrTokenRefused, err)
	case errors.Is(err, workloads.ErrWorkerTokenUsed):
		return none, fmt.Errorf("%w: %w", workerapi.ErrTokenUsed, err)
	case err != nil:
		return none, err
	}

	return record, nil
}

// Worker returns a worker that nobody has removed.
func (r workerRecords) Worker(ctx context.Context, id string) (workloads.WorkerRecord, error) {
	return r.joins.Worker(ctx, id)
}

// LastingKey returns a worker's public key, also of a removed one.
func (r workerRecords) LastingKey(ctx context.Context, id string) ([]byte, error) {
	return r.joins.StoredKey(ctx, id)
}

// actor names the person behind a request on the API socket, as a record keeps it.
func actor(ctx context.Context) string {
	caller, _ := httpserver.CallerFrom(ctx)

	return "uid:" + strconv.Itoa(caller.UID)
}

// workerTokens are the records of worker tokens as their routes call them.
type workerTokens struct {
	joins workerJoins
	open  bool // Whether the server has a worker API.
}

// CreateWorkerToken creates a token, which only a server with a worker API can do.
func (t workerTokens) CreateWorkerToken(ctx context.Context) (workersapi.Token, error) {
	var none workersapi.Token

	if !t.open {
		return none, problemdetails.New(http.StatusConflict, "NoWorkerAPI",
			"the server has no worker API: set server.worker_api_origin, and start it again")
	}

	token, err := t.joins.CreateToken(ctx, actor(ctx))
	if err != nil {
		return none, err
	}

	return tokenView(token), nil
}

// WorkerTokens lists the tokens.
func (t workerTokens) WorkerTokens(ctx context.Context) ([]workersapi.Token, error) {
	tokens, err := t.joins.ListTokens(ctx)
	if err != nil {
		return nil, err
	}

	shown := make([]workersapi.Token, 0, len(tokens))
	for _, token := range tokens {
		shown = append(shown, tokenView(token))
	}

	return shown, nil
}

// DeleteWorkerToken ends a token that nobody has used.
func (t workerTokens) DeleteWorkerToken(ctx context.Context, id string) error {
	err := t.joins.DeleteToken(ctx, actor(ctx), id)

	switch {
	case errors.Is(err, workloads.ErrWorkerTokenNotFound):
		return fmt.Errorf("%w: %w", workersapi.ErrTokenNotFound, err)
	case errors.Is(err, workloads.ErrWorkerTokenUsed):
		return fmt.Errorf("%w: %w", workersapi.ErrTokenUsed, err)
	default:
		return err
	}
}

func tokenView(token workloads.WorkerToken) workersapi.Token {
	return workersapi.Token{
		ID: token.ID, CreatedAt: token.CreatedAt, ExpiresAt: token.ExpiresAt,
		UsedBy: token.WorkerID,
	}
}

// workerDirectory names who removes a worker, for the audit record.
type workerDirectory struct {
	workersapi.Directory

	module *workloadsserver.Module
}

// Remove removes a worker on behalf of the caller of the request.
func (d workerDirectory) Remove(
	ctx context.Context, ref, id string, revision uint64, force bool,
) (workloads.Removal, error) {
	return d.module.RemoveWorker(ctx, actor(ctx), ref, id, revision, force)
}
