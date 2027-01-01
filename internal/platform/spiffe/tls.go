// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"time"

	"github.com/spiffe/go-spiffe/v2/bundle/x509bundle"
	"github.com/spiffe/go-spiffe/v2/spiffeid"
	"github.com/spiffe/go-spiffe/v2/spiffetls/tlsconfig"
	"github.com/spiffe/go-spiffe/v2/svid/x509svid"
)

const http2 = "h2"

// CertificateSource returns the certificate that this side shows, at each handshake,
// so it can change while the program runs.
type CertificateSource func() (*tls.Certificate, error)

// BundleSource returns the present trust bundle, at each handshake.
type BundleSource func() Bundle

// The server's side checks its peer in VerifyConnection, which also runs for a
// resumed session, unlike VerifyPeerCertificate. A client's side keeps no sessions.

// ClientConfig is for a caller of the worker API, the workload API or the af API. It
// accepts only a server that shows a certificate with the server's own ID, and checks
// that before it sends anything. A nil certificate shows none, as at a join.
func ClientConfig(trust BundleSource, certificate CertificateSource) *tls.Config {
	config := newConfig()
	config.SessionTicketsDisabled = true
	config.VerifyConnection = requireHTTP2

	server := func(id spiffeid.ID) error {
		if id.String() != ServerID(trust().domain).String() {
			return refuse(CheckSubject)
		}

		return nil
	}
	// The library turns off Go's check of the name in the address, and checks the
	// certificate against the bundle and then the ID in its place.
	tlsconfig.HookTLSClientConfig(config, authorities{trust}, tlsconfig.AdaptMatcher(server))

	check := config.VerifyPeerCertificate
	config.VerifyPeerCertificate = func(raw [][]byte, chains [][]*x509.Certificate) error {
		return certificateRefusal(check(raw, chains))
	}

	if certificate != nil {
		config.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return certificate()
		}
	}

	return config
}

// WorkerAPIConfig is the server's side of the worker API. It requests a certificate
// and accepts only a worker's. It also takes a connection without one, because a join
// has none, so a handler calls [WorkerAtRequest] on every other route.
func WorkerAPIConfig(trust BundleSource, certificate CertificateSource) *tls.Config {
	return clientAuthAPIConfig(trust, certificate, KindWorker)
}

// AFAPIConfig is the server's side of the af API. It requests a certificate and accepts
// only an af sign-in's. It also takes a connection without one, because a sign-in has
// none, so a handler calls [AFAtRequest] on every other route.
func AFAPIConfig(trust BundleSource, certificate CertificateSource) *tls.Config {
	return clientAuthAPIConfig(trust, certificate, KindAF)
}

func clientAuthAPIConfig(
	trust BundleSource, certificate CertificateSource, kind Kind,
) *tls.Config {
	config := serverConfig(certificate)
	config.ClientAuth = tls.RequestClientCert
	config.VerifyConnection = func(state tls.ConnectionState) error {
		err := requireHTTP2(state)
		if err != nil || len(state.PeerCertificates) == 0 {
			return err
		}

		caller, err := verify(state.PeerCertificates, trust)
		if err != nil {
			return err
		}

		return requireKind(caller, trust().domain, kind)
	}

	return config
}

// WorkloadAPIConfig is the server's side of the workload API. It never requests a
// certificate, because a caller there shows a token.
func WorkloadAPIConfig(certificate CertificateSource) *tls.Config {
	config := serverConfig(certificate)
	config.VerifyConnection = requireHTTP2

	return config
}

// WorkerAtRequest returns the worker of a request on the worker API. A handler calls
// it for every request, because the certificate of an open connection can end. The
// caller still has to check the worker and the certificate against the server's
// records.
func WorkerAtRequest(
	connection *tls.ConnectionState, domain TrustDomain, now time.Time,
) (ID, error) {
	return atRequest(connection, domain, KindWorker, now)
}

// AFAtRequest returns the af sign-in of a request on the af API. A handler calls it
// for every request, because the certificate of an open connection can end. The caller
// still has to check the sign-in and the certificate against the server's records.
func AFAtRequest(
	connection *tls.ConnectionState, domain TrustDomain, now time.Time,
) (ID, error) {
	return atRequest(connection, domain, KindAF, now)
}

func atRequest(
	connection *tls.ConnectionState, domain TrustDomain, kind Kind, now time.Time,
) (ID, error) {
	if connection == nil || len(connection.PeerCertificates) == 0 {
		return ID{}, refuse(CheckNoCertificate)
	}

	leaf := connection.PeerCertificates[0]

	caller, err := certificateID(leaf)
	if err != nil {
		return ID{}, err
	}

	err = requireKind(caller, domain, kind)
	if err != nil {
		return ID{}, err
	}

	if now.After(leaf.NotAfter) {
		return ID{}, refuse(CheckExpiry)
	}

	return caller, nil
}

// verify checks a peer's certificate against the authority in the bundle, and returns
// its ID.
func verify(certificates []*x509.Certificate, trust BundleSource) (ID, error) {
	_, _, err := x509svid.Verify(certificates, authorities{trust})
	if err != nil {
		return ID{}, certificateRefusal(err)
	}

	return certificateID(certificates[0])
}

// certificateRefusal keeps a refusal of the ID, and makes one of the library's error.
func certificateRefusal(err error) error {
	var refusal *RefusalError
	if err == nil || errors.As(err, &refusal) {
		return err
	}

	return &RefusalError{Check: CheckCertificate, cause: err}
}

// authorities gives the library the present bundle.
type authorities struct{ trust BundleSource }

// GetX509BundleForTrustDomain has no authority for another trust domain.
func (a authorities) GetX509BundleForTrustDomain(
	domain spiffeid.TrustDomain,
) (*x509bundle.Bundle, error) {
	bundle := a.trust()
	if bundle.domain.domain != domain {
		return nil, ErrBundle
	}

	return x509bundle.FromX509Authorities(domain, bundle.authorities), nil
}

// certificateID returns the only URI of a certificate, if it's one of afakt's IDs.
func certificateID(certificate *x509.Certificate) (ID, error) {
	found, err := x509svid.IDFromCert(certificate)
	if err != nil {
		return ID{}, &RefusalError{Check: CheckCertificate, cause: err}
	}

	id, err := ParseID(found.String())
	if err != nil {
		return ID{}, refuse(CheckSubject)
	}

	return id, nil
}

func requireKind(id ID, domain TrustDomain, kind Kind) error {
	if id.kind != kind || id.domain != domain {
		return refuse(CheckSubject)
	}

	return nil
}

func newConfig() *tls.Config {
	config := new(tls.Config)
	config.MinVersion = tls.VersionTLS13
	config.NextProtos = []string{http2}

	return config
}

func serverConfig(certificate CertificateSource) *tls.Config {
	config := newConfig()
	// A resumed session skips the client's proof that it has its certificate's key.
	config.SessionTicketsDisabled = true
	config.GetCertificate = func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		return certificate()
	}

	return config
}

// requireHTTP2 also refuses a peer that offers no protocol, which TLS itself allows.
func requireHTTP2(state tls.ConnectionState) error {
	if state.NegotiatedProtocol != http2 {
		return refuse(CheckProtocol)
	}

	return nil
}
