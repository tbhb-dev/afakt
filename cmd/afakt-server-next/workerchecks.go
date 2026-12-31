// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The module of identity and the checks of internal/platform/spiffe, as the routes of
// the worker API and the workload API call them.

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
	"strings"
	"time"

	workerapi "go.tbhb.dev/afakt/internal/httpapi/worker"
	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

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
	WorkloadToken(ctx context.Context, wanted identity.WorkloadToken) (identity.Token, error)
	WorkloadCertificate(
		ctx context.Context, workloadID string, request secrets.Bytes,
	) (*x509.Certificate, error)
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

// WorkloadToken signs one token of a workload's instance.
func (a authority) WorkloadToken(
	ctx context.Context, wanted identity.WorkloadToken,
) (identity.Token, error) {
	return a.issuer.WorkloadToken(ctx, wanted)
}

// WorkloadCertificate signs a workload's certificate.
func (a authority) WorkloadCertificate(
	ctx context.Context, workloadID string, request secrets.Bytes,
) (*x509.Certificate, error) {
	return a.issuer.WorkloadCertificate(ctx, workloadID, request)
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
			Serial: chain[0].SerialNumber.Text(hexBase),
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

// workloadProofs are the checks of a workload's token, with the authority's keys.
type workloadProofs struct{ authority authority }

// Token runs steps 1 to 5 of the checks on a workload's token.
func (p workloadProofs) Token(
	ctx context.Context, authorization secrets.Bytes, audience identity.Audience,
) (workloadapi.Proof, error) {
	var none workloadapi.Proof

	bundle, err := p.authority.bundle()
	if err != nil {
		return none, err
	}

	keys, err := p.authority.issuer.TokenKeys(ctx)
	if err != nil {
		return none, fmt.Errorf("read the token keys: %w", err)
	}

	// The check of the token reads the computer's clock, as the library does.
	checked, err := spiffe.CheckWorkloadToken(
		spiffe.NewSecret(string(authorization.Reveal())), bundle.TrustDomain(),
		spiffe.Service(audience),
		func(keyID string) (crypto.PublicKey, bool) {
			key, found := keys[keyID]

			return key, found
		},
	)
	if err != nil {
		// A refusal of the checks quotes nothing of the token.
		return none, fmt.Errorf("%w: %w", workloadapi.ErrProofRefused, err)
	}

	return workloadapi.Proof{
		WorkloadID: checked.Subject.Part(), Instance: checked.Instance,
		VouchedAt: checked.VouchedAt,
	}, nil
}

// proofError makes a refusal of the checks one of the routes, which keeps its rule,
// in the words that an audit record takes.
func proofError(err error) error {
	if refused, ok := errors.AsType[*spiffe.RefusalError](err); ok {
		words := strings.NewReplacer(",", "", " ", "-", "_", "-")

		return &workerapi.RefusalError{
			Rule: words.Replace(string(refused.Check)), WorkerID: "", Serial: "",
		}
	}

	return err
}
