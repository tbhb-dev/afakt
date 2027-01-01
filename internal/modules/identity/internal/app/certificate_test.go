// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
	"net"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// hostileRequest asks for the server's name, another worker's, and an authority's rights.
func hostileRequest(t *testing.T, key crypto.Signer) secrets.Bytes {
	t.Helper()

	basic, err := asn1.Marshal(struct{ IsCA bool }{true})
	if err != nil {
		t.Fatal(err)
	}

	var signs asn1.BitString

	signs.Bytes, signs.BitLength = []byte{0x06}, 7

	usage, err := asn1.Marshal(signs)
	if err != nil {
		t.Fatal(err)
	}

	var template x509.CertificateRequest

	template.Subject.CommonName = "server"
	template.DNSNames = []string{trustDomain}
	template.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}

	for _, path := range []string{"/server", "/worker/another"} {
		var name url.URL

		name.Scheme, name.Host, name.Path = "spiffe", trustDomain, path
		template.URIs = append(template.URIs, &name)
	}

	template.ExtraExtensions = []pkix.Extension{
		{Id: asn1.ObjectIdentifier{2, 5, 29, 19}, Critical: true, Value: basic},
		{Id: asn1.ObjectIdentifier{2, 5, 29, 15}, Critical: true, Value: usage},
	}

	return request(t, template, key)
}

// ordinary checks that a certificate has the ID, the key of the request, and nothing that
// the request asked for.
func ordinary(
	t *testing.T, certificate, authority *x509.Certificate, want string, key crypto.Signer,
	lifetime time.Duration,
) {
	t.Helper()

	public, ok := key.Public().(*ecdsa.PublicKey)
	if !ok || !public.Equal(certificate.PublicKey) {
		t.Error("the certificate has another public key than the request")
	}

	ordinaryNames(t, certificate, want)
	ordinaryRights(t, certificate, lifetime)

	for _, use := range []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth} {
		err := verify(certificate, authority, noon(), use)
		if err != nil {
			t.Error(err)
		}
	}
}

func ordinaryNames(t *testing.T, certificate *x509.Certificate, want string) {
	t.Helper()

	others := len(certificate.DNSNames) + len(certificate.IPAddresses) +
		len(certificate.EmailAddresses)
	if !slices.Equal(uris(certificate), []string{want}) || certificate.Subject.String() != "" ||
		others != 0 {
		t.Errorf("names %q, %q, %q", uris(certificate), certificate.Subject, certificate.DNSNames)
	}
}

func ordinaryRights(t *testing.T, certificate *x509.Certificate, lifetime time.Duration) {
	t.Helper()

	both := []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}
	if certificate.IsCA || !certificate.BasicConstraintsValid ||
		certificate.KeyUsage != x509.KeyUsageDigitalSignature ||
		!slices.Equal(certificate.ExtKeyUsage, both) {
		t.Errorf("CA %v, key usage %d, extended %v",
			certificate.IsCA, certificate.KeyUsage, certificate.ExtKeyUsage)
	}

	if !certificate.NotBefore.Equal(noon().Add(-10*time.Minute)) ||
		!certificate.NotAfter.Equal(noon().Add(lifetime)) {
		t.Errorf("valid from %v to %v", certificate.NotBefore, certificate.NotAfter)
	}

	// RFC 5280 wants a positive number of at most 20 octets.
	if certificate.SerialNumber.Sign() != 1 || certificate.SerialNumber.BitLen() > 159 ||
		certificate.SerialNumber.BitLen() < 64 {
		t.Errorf("serial number of %d bits", certificate.SerialNumber.BitLen())
	}
}

// The ID comes from the caller, and only the public key from the request.
func TestNameFromARequest(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	authority := server.authority(t)
	key := newKey(t)

	certificate, err := issuer.WorkerCertificate(t.Context(), worker, hostileRequest(t, key))
	certificate = must(t, certificate, err)
	ordinary(
		t, certificate, authority, "spiffe://"+trustDomain+"/worker/"+worker, key,
		time.Hour,
	)

	certificate, err = issuer.AFCertificate(t.Context(), worker, hostileRequest(t, key))
	certificate = must(t, certificate, err)
	ordinary(
		t, certificate, authority, "spiffe://"+trustDomain+"/af/"+worker, key,
		24*time.Hour,
	)

	certificate, err = issuer.WorkloadCertificate(t.Context(), workload, hostileRequest(t, key))
	certificate = must(t, certificate, err)
	ordinary(
		t, certificate, authority, "spiffe://"+trustDomain+"/workload/"+workload, key,
		identity.CertificateLifetime,
	)

	// The certificate can't sign one, even for somebody who has its key.
	child := signBy(t, certificate, key, newKey(t).Public(), big.NewInt(1))

	var options x509.VerifyOptions

	options.Roots, options.Intermediates = x509.NewCertPool(), x509.NewCertPool()
	options.CurrentTime, options.KeyUsages = noon(), []x509.ExtKeyUsage{x509.ExtKeyUsageAny}
	options.Roots.AddCert(authority)
	options.Intermediates.AddCert(certificate)

	_, err = child.Verify(options)
	if err == nil {
		t.Error("a certificate below a party's certificate passes")
	}
}

// signBy signs a certificate as parent's key would, with the other fields of the parent.
func signBy(
	t *testing.T, parent *x509.Certificate, with crypto.Signer, public crypto.PublicKey,
	serial *big.Int,
) *x509.Certificate {
	t.Helper()

	var template x509.Certificate

	template.SerialNumber, template.URIs = serial, parent.URIs
	template.NotBefore, template.NotAfter = noon(), noon().Add(time.Hour)
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}

	der, err := x509.CreateCertificate(rand.Reader, &template, parent, public, with)
	if err != nil {
		t.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(der)

	return must(t, certificate, err)
}

// An ID that a caller passes can't turn into another kind of ID.
func TestPartyIDs(t *testing.T) {
	t.Parallel()

	issuer := newServer(t).start(t)

	for _, bad := range []string{
		"", ".", "..", "a/b", "../server", "a?b", "a#b", "a%2fb", "ü", "a b",
		string(make([]byte, 129)), strings.Repeat("w", 129),
	} {
		_, workerErr := issuer.WorkerCertificate(t.Context(), bad, plainRequest(t))
		_, afErr := issuer.AFCertificate(t.Context(), bad, plainRequest(t))
		_, workloadErr := issuer.WorkloadCertificate(t.Context(), bad, plainRequest(t))
		_, join := issuer.JoinToken(t.Context(), bad)
		_, afToken := issuer.AFToken(t.Context(), bad)
		_, token := issuer.WorkloadToken(t.Context(),
			wanted(bad, 1, identity.AudienceAPI, noZeroTime))

		for _, err := range []error{workerErr, afErr, workloadErr, join, afToken, token} {
			if !errors.Is(err, identity.ErrInvalid) {
				t.Errorf("ID %q: %v", bad, err)
			}
		}
	}
}

// Each certificate has the ID of its kind, and the authority's has the trust domain's.
func TestIDs(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)

	own, err := issuer.ServerCertificate(t.Context())
	own = must(t, own, err)
	worker, err := issuer.WorkerCertificate(t.Context(), "w_1", plainRequest(t))
	worker = must(t, worker, err)
	afCert, err := issuer.AFCertificate(t.Context(), "a_1", plainRequest(t))
	afCert = must(t, afCert, err)
	workload, err := issuer.WorkloadCertificate(t.Context(), "W-2.x", plainRequest(t))
	workload = must(t, workload, err)

	base := "spiffe://" + trustDomain

	for want, got := range map[string]*x509.Certificate{
		base:                     server.authority(t),
		base + "/server":         must(t, own.Leaf, nil),
		base + "/worker/w_1":     worker,
		base + "/af/a_1":         afCert,
		base + "/workload/W-2.x": workload,
	} {
		if !slices.Equal(uris(got), []string{want}) {
			t.Errorf("got %q, want %s", uris(got), want)
		}
	}

	// An ID of the longest length still gets one.
	_, err = issuer.WorkloadCertificate(t.Context(), strings.Repeat("w", 128), plainRequest(t))
	if err != nil {
		t.Error(err)
	}
}

// refusedRequests are requests that get no certificate.
func refusedRequests(t *testing.T) map[string]secrets.Bytes {
	t.Helper()

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	_, edwards, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	p384 = must(t, p384, err)
	p224, err := ecdsa.GenerateKey(elliptic.P224(), rand.Reader)
	p224 = must(t, p224, err)

	good := plainRequest(t)
	der := decode(t, good.Reveal()).Bytes
	unsigned := slices.Clone(der)
	unsigned[len(unsigned)-4] ^= 1

	var empty x509.CertificateRequest

	return map[string]secrets.Bytes{
		"RSA":             request(t, empty, rsaKey),
		"Ed25519":         request(t, empty, edwards),
		"P-384":           request(t, empty, p384),
		"P-224":           request(t, empty, p224),
		"a bad signature": pemBytes("CERTIFICATE REQUEST", unsigned),
		"not PEM":         secrets.NewBytes(der),
		"another block":   pemBytes("CERTIFICATE", der),
		"not a request":   pemBytes("CERTIFICATE REQUEST", []byte("made-up")),
		"nothing":         secrets.NewBytes(nil),
	}
}

func TestRefusedRequests(t *testing.T) {
	t.Parallel()

	issuer := newServer(t).start(t)

	for name, refused := range refusedRequests(t) {
		_, workerErr := issuer.WorkerCertificate(t.Context(), worker, refused)
		_, afErr := issuer.AFCertificate(t.Context(), worker, refused)
		_, workloadErr := issuer.WorkloadCertificate(t.Context(), workload, refused)

		for _, err := range []error{workerErr, afErr, workloadErr} {
			if !errors.Is(err, identity.ErrRequest) {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

// A row is committed before a worker's certificate leaves the module.
func TestWorkerCertificateIsListed(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	ctx := t.Context()

	certificate, err := issuer.WorkerCertificate(ctx, worker, plainRequest(t))
	certificate = must(t, certificate, err)

	err = issuer.CheckWorkerCertificate(ctx, worker, certificate)
	if err != nil {
		t.Error(err)
	}

	err = issuer.CheckWorkerCertificate(ctx, worker, nil)
	if !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Errorf("no certificate: %v", err)
	}

	// A workload's certificate isn't on the list.
	other, err := issuer.WorkloadCertificate(t.Context(), workload, plainRequest(t))
	other = must(t, other, err)

	err = issuer.CheckWorkerCertificate(ctx, workload, other)
	if !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Errorf("a workload's certificate: %v", err)
	}

	err = issuer.ForgetWorkerCertificates(ctx, worker)
	if err != nil {
		t.Fatal(err)
	}

	err = issuer.CheckWorkerCertificate(ctx, worker, certificate)
	if !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Errorf("after forgetting: %v", err)
	}
}

// An af certificate with the same raw ID is listed apart from a worker's.
func TestAFCertificateIsListed(t *testing.T) {
	t.Parallel()

	issuer := newServer(t).start(t)
	ctx := t.Context()

	workerCert, err := issuer.WorkerCertificate(ctx, worker, plainRequest(t))
	workerCert = must(t, workerCert, err)

	afCert, err := issuer.AFCertificate(ctx, worker, plainRequest(t))
	afCert = must(t, afCert, err)

	err = issuer.CheckAFCertificate(ctx, worker, afCert)
	if err != nil {
		t.Error(err)
	}

	err = issuer.CheckWorkerCertificate(ctx, worker, afCert)
	if !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Errorf("an af certificate passed for a worker: %v", err)
	}

	err = issuer.CheckAFCertificate(ctx, worker, workerCert)
	if !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Errorf("a worker certificate passed for af: %v", err)
	}

	err = issuer.ForgetWorkerCertificates(ctx, worker)
	if err != nil {
		t.Fatal(err)
	}

	// Forgetting the worker leaves the af entry with the same raw ID intact.
	err = issuer.CheckAFCertificate(ctx, worker, afCert)
	if err != nil {
		t.Errorf("forgetting worker affected af entry: %v", err)
	}

	err = issuer.ForgetAFCertificates(ctx, worker)
	if err != nil {
		t.Fatal(err)
	}

	err = issuer.CheckAFCertificate(ctx, worker, afCert)
	if !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Errorf("after forgetting af: %v", err)
	}
}

// Forgetting one af sign-in leaves another's entry, and that of a worker with its ID.
func TestForgetAFCertificates(t *testing.T) {
	t.Parallel()

	issuer := newServer(t).start(t)
	ctx := t.Context()

	forgotten, err := issuer.AFCertificate(ctx, worker, plainRequest(t))
	forgotten = must(t, forgotten, err)
	another, err := issuer.AFCertificate(ctx, "another", plainRequest(t))
	another = must(t, another, err)
	ofWorker, err := issuer.WorkerCertificate(ctx, worker, plainRequest(t))
	ofWorker = must(t, ofWorker, err)

	err = issuer.ForgetAFCertificates(ctx, worker)
	if err != nil {
		t.Fatal(err)
	}

	err = issuer.CheckAFCertificate(ctx, worker, forgotten)
	if !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Errorf("the forgotten sign-in: %v", err)
	}

	err = issuer.CheckAFCertificate(ctx, "another", another)
	if err != nil {
		t.Errorf("another sign-in: %v", err)
	}

	err = issuer.CheckWorkerCertificate(ctx, worker, ofWorker)
	if err != nil {
		t.Errorf("the worker with the same ID: %v", err)
	}
}

// Without its row, no certificate leaves. A database that can't answer also isn't a
// certificate that nobody issued, which raises an alarm.
func TestListFails(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	ctx := t.Context()

	certificate, err := issuer.WorkerCertificate(ctx, worker, plainRequest(t))
	certificate = must(t, certificate, err)
	server.records.list = errCrash

	for _, issue := range []func(context.Context, string, secrets.Bytes) (*x509.Certificate, error){
		issuer.WorkerCertificate, issuer.AFCertificate,
	} {
		unlisted, err := issue(ctx, worker, plainRequest(t))
		if !errors.Is(err, errCrash) || unlisted != nil {
			t.Errorf("without a row, the certificate left: %v", err)
		}
	}

	server.records.read, server.records.forget = errCrash, errCrash

	for _, err := range []error{
		issuer.CheckWorkerCertificate(ctx, worker, certificate),
		issuer.ForgetWorkerCertificates(ctx, worker),
		issuer.CheckAFCertificate(ctx, worker, certificate),
		issuer.ForgetAFCertificates(ctx, worker),
	} {
		if !errors.Is(err, errCrash) || errors.Is(err, identity.ErrCertificateUnknown) {
			t.Errorf("a failing database: %v", err)
		}
	}
}

// Whoever has a copy of the authority's key still isn't on the list.
func TestCopiedAuthorityKey(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	authority := server.authority(t)
	ctx, key := t.Context(), newKey(t)

	var empty x509.CertificateRequest

	listed, err := issuer.WorkerCertificate(ctx, worker, request(t, empty, key))
	listed = must(t, listed, err)

	stolen, err := x509.ParseECPrivateKey(decode(t, server.keys.value(t)).Bytes)
	stolen = must(t, stolen, err)
	thief := newKey(t).Public()

	// A forged certificate has the authority's signature and the worker's ID.
	forge := func(serial *big.Int, public crypto.PublicKey) *x509.Certificate {
		template := *listed
		template.SerialNumber = serial

		der, err := x509.CreateCertificate(rand.Reader, &template, authority, public, stolen)
		if err != nil {
			t.Fatal(err)
		}

		forged, err := x509.ParseCertificate(der)
		forged = must(t, forged, err)

		// The chain is fine, so only the list can refuse it.
		err = verify(forged, authority, noon(), x509.ExtKeyUsageClientAuth)
		if err != nil {
			t.Fatal(err)
		}

		return forged
	}

	for name, attempt := range map[string]struct {
		certificate *x509.Certificate
		worker      string
	}{
		"its own serial number":          {forge(big.NewInt(7), thief), worker},
		"a serial number from the list":  {forge(listed.SerialNumber, thief), worker},
		"the listed key and another ID":  {forge(listed.SerialNumber, key.Public()), "another"},
		"the listed key, another number": {forge(big.NewInt(8), key.Public()), worker},
		"the genuine one as another's":   {listed, "another"},
	} {
		err = issuer.CheckWorkerCertificate(ctx, attempt.worker, attempt.certificate)
		if !errors.Is(err, identity.ErrCertificateUnknown) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The server's certificate renews at a handshake, in the second half of its lifetime.
func TestServerCertificate(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	authority := server.authority(t)

	first, err := issuer.ServerCertificate(t.Context())
	first = must(t, first, err)
	leaf := must(t, first.Leaf, nil)

	if !slices.Equal(uris(leaf), []string{"spiffe://" + trustDomain + "/server"}) {
		t.Errorf("names %q", uris(leaf))
	}

	server.advance(30*time.Minute - time.Second)

	same, err := issuer.ServerCertificate(t.Context())
	if err != nil || same != first {
		t.Error("renewed in the first half:", err)
	}

	server.advance(time.Second)

	second, err := issuer.ServerCertificate(t.Context())
	second = must(t, second, err)
	renewed := must(t, second.Leaf, nil)

	if second == first || renewed.Equal(leaf) {
		t.Fatal("not renewed in the second half")
	}

	public, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || public.Equal(renewed.PublicKey) {
		t.Error("the new certificate has the old key")
	}

	handshake(t, func() (*tls.Certificate, error) {
		return issuer.ServerCertificate(t.Context())
	}, authority, *server.now)
}

// handshake has crypto/tls sign with the key that prints nothing, and a peer verify the
// certificate against the authority. The server shows it as a client here, because a
// server's ID is no host name, which crypto/tls would check.
func handshake(
	t *testing.T, certificate func() (*tls.Certificate, error),
	authority *x509.Certificate, now time.Time,
) {
	t.Helper()

	near, far := net.Pipe()
	defer func() { _, _ = near.Close(), far.Close() }()

	other, roots := peer(t, now)
	clock := func() time.Time { return now }
	done := make(chan error)

	var accepting, calling tls.Config

	accepting.MinVersion, accepting.Time = tls.VersionTLS13, clock
	accepting.SessionTicketsDisabled = true
	accepting.Certificates = []tls.Certificate{other}
	accepting.ClientAuth, accepting.ClientCAs = tls.RequireAndVerifyClientCert, x509.NewCertPool()
	accepting.ClientCAs.AddCert(authority)

	go func() { done <- tls.Server(far, &accepting).HandshakeContext(t.Context()) }()

	calling.MinVersion, calling.Time = tls.VersionTLS13, clock
	calling.RootCAs, calling.ServerName = roots, peerName
	calling.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		return certificate()
	}

	client := tls.Client(near, &calling)

	err := client.HandshakeContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// In TLS 1.3, the client is done before the server has checked its certificate.
	go func() { _, _ = client.Read(make([]byte, 1)) }()

	err = <-done
	if err != nil {
		t.Error(err)
	}
}

const peerName = "peer.test"

// peer is the other end of a handshake, with a certificate of its own for a host name.
func peer(t *testing.T, now time.Time) (tls.Certificate, *x509.CertPool) {
	t.Helper()

	key := newKey(t)

	var template x509.Certificate

	template.SerialNumber, template.DNSNames = big.NewInt(1), []string{peerName}
	template.NotBefore, template.NotAfter = now.Add(-time.Hour), now.Add(time.Hour)

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(der)
	certificate = must(t, certificate, err)

	roots := x509.NewCertPool()
	roots.AddCert(certificate)

	var made tls.Certificate

	made.Certificate, made.PrivateKey = [][]byte{der}, key

	return made, roots
}
