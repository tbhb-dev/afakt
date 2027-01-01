// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package spiffetest stands in for the server's authority in tests. It makes
// authorities, certificates, tokens, and statements in memory: the right ones, and
// wrong ones.
package spiffetest

import (
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/url"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jose-util/generator"
	"github.com/go-jose/go-jose/v4/jwt"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// The lifetimes that RFC 0023 gives, so that a test's proofs look like real ones.
const (
	algorithmField      = "alg"
	certificateLifetime = time.Hour
	backdate            = 10 * time.Minute
	tokenLifetime       = 5 * time.Minute
	authorityBackdate   = 24 * time.Hour
	authorityLifetime   = 10 * 365 * 24 * time.Hour
)

// Authority is one deployment's authority, with its certificate key and its token key.
type Authority struct {
	Domain      spiffe.TrustDomain
	Certificate *x509.Certificate
	// KeyID is the kid of the token key.
	KeyID string

	key, tokenKey spiffe.Key
	tokenPublic   crypto.PublicKey
}

// NewAuthority makes an authority for this trust domain, with new keys.
func NewAuthority(tb testing.TB, domain string) *Authority {
	tb.Helper()

	parsed, err := spiffe.ParseTrustDomain(domain)
	check(tb, err)

	key, public := NewKey(tb)
	tokenKey, tokenPublic := NewKey(tb)
	now := time.Now()
	template := new(x509.Certificate)
	template.SerialNumber = serial(tb)
	template.NotBefore = now.Add(-authorityBackdate)
	template.NotAfter = now.Add(authorityLifetime)
	template.IsCA, template.BasicConstraintsValid, template.MaxPathLenZero = true, true, true
	template.KeyUsage = x509.KeyUsageCertSign
	template.URIs = uris(tb, "spiffe://"+domain)

	return &Authority{
		Domain:      parsed,
		Certificate: sign(tb, template, template, public, key),
		KeyID:       random(tb),
		key:         key,
		tokenKey:    tokenKey,
		tokenPublic: tokenPublic,
	}
}

// Bundle returns the authority's trust bundle with the sequence number 1.
func (a *Authority) Bundle(tb testing.TB) spiffe.Bundle {
	tb.Helper()

	bundle, err := spiffe.NewBundle(a.Domain, 1, a.Certificate)
	check(tb, err)

	return bundle
}

// Trust returns the bundle as a [spiffe.BundleSource].
func (a *Authority) Trust(tb testing.TB) spiffe.BundleSource {
	tb.Helper()

	bundle := a.Bundle(tb)

	return func() spiffe.Bundle { return bundle }
}

// TokenKeys finds the public half of the token key by its kid.
func (a *Authority) TokenKeys() spiffe.TokenKeys {
	return func(keyID string) (crypto.PublicKey, bool) { return a.tokenPublic, keyID == a.KeyID }
}

// FillEncoders signs a token of each kind and a statement, and writes a trust bundle.
// Call it before [testing/synctest.Test] opens a bubble that does one of these. go-jose
// keeps an encoder for each type in a global table, behind a [sync.WaitGroup]. One that
// a bubble made crashes a later Wait from outside every bubble.
func FillEncoders(tb testing.TB) {
	tb.Helper()

	const subject = "01kd2y8m3zf5s9q7v4x6n0t1ab"

	authority := NewAuthority(tb, "prod.example.com")
	_, err := authority.Bundle(tb).Marshal()
	check(tb, err)

	authority.WorkloadToken(tb, subject, spiffe.ServiceWorkloadAPI) // With each claim.
	authority.JoinToken(tb, subject)
	authority.AFToken(tb, subject)

	worker, err := spiffe.WorkerID(authority.Domain, subject)
	check(tb, err)

	key, _ := NewKey(tb)
	_, err = spiffe.SignStatement(key, worker, NewCertificateRequest(tb), time.Now())
	check(tb, err)
}

// Change makes a certificate wrong, or different, before the authority signs it.
type Change func(*x509.Certificate)

// Ends sets the end of a certificate, which is otherwise an hour from now.
func Ends(at time.Time) Change {
	return func(certificate *x509.Certificate) { certificate.NotAfter = at }
}

// MaySign makes a certificate that may sign others.
func MaySign(certificate *x509.Certificate) {
	certificate.IsCA = true
	certificate.KeyUsage |= x509.KeyUsageCertSign
}

// Issue signs a certificate with these URIs and a new key, and returns both. A right
// one has one URI and no change.
func (a *Authority) Issue(tb testing.TB, names []string, changes ...Change) *tls.Certificate {
	tb.Helper()

	key, public := NewKey(tb)
	signed := a.Certify(tb, public, names, changes...)
	certificate := new(tls.Certificate)
	certificate.Certificate = [][]byte{signed.Raw}
	certificate.PrivateKey, certificate.Leaf = key.Reveal(), signed

	return certificate
}

// Certify signs a certificate with these URIs for a public key whose private half is
// somebody else's, as for a certificate request.
func (a *Authority) Certify(
	tb testing.TB, public crypto.PublicKey, names []string, changes ...Change,
) *x509.Certificate {
	tb.Helper()

	now := time.Now()
	template := new(x509.Certificate)
	template.SerialNumber = serial(tb)
	template.NotBefore, template.NotAfter = now.Add(-backdate), now.Add(certificateLifetime)
	template.BasicConstraintsValid = true
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{
		x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth,
	}
	template.URIs = uris(tb, names...)

	for _, change := range changes {
		change(template)
	}

	return sign(tb, template, a.Certificate, public, a.key)
}

// Server issues the server's certificate.
func (a *Authority) Server(tb testing.TB) *tls.Certificate {
	tb.Helper()

	return a.Issue(tb, []string{spiffe.ServerID(a.Domain).String()})
}

// Worker issues the certificate of the worker with this ID in the server.
func (a *Authority) Worker(tb testing.TB, id string) *tls.Certificate {
	tb.Helper()

	worker, err := spiffe.WorkerID(a.Domain, id)
	check(tb, err)

	return a.Issue(tb, []string{worker.String()})
}

// Workload issues the certificate of the workload with this ID in the server.
func (a *Authority) Workload(tb testing.TB, id string) *tls.Certificate {
	tb.Helper()

	workload, err := spiffe.WorkloadID(a.Domain, id)
	check(tb, err)

	return a.Issue(tb, []string{workload.String()})
}

// AF issues the certificate of the af sign-in with this ID in the server.
func (a *Authority) AF(tb testing.TB, id string) *tls.Certificate {
	tb.Helper()

	af, err := spiffe.AFID(a.Domain, id)
	check(tb, err)

	return a.Issue(tb, []string{af.String()})
}

// Source returns a certificate that doesn't change.
func Source(certificate *tls.Certificate) spiffe.CertificateSource {
	return func() (*tls.Certificate, error) { return certificate, nil }
}

// TokenHeader returns the header of a right token.
func (a *Authority) TokenHeader() map[string]any {
	return map[string]any{
		algorithmField: spiffe.Algorithm, "typ": spiffe.TokenType, "kid": a.KeyID,
	}
}

// TokenClaims returns the claims of a right token from now on. A workload's has the
// instance 1, and the one for the workload API also has vouched_at.
func (a *Authority) TokenClaims(
	tb testing.TB,
	subject spiffe.ID,
	service spiffe.Service,
) map[string]any {
	tb.Helper()

	audience, err := spiffe.Audience(a.Domain, service)
	check(tb, err)

	now := time.Now()
	claims := map[string]any{
		"sub": subject.String(),
		"aud": []string{audience.String()},
		"iat": now.Unix(),
		"exp": now.Add(tokenLifetime).Unix(),
		"jti": random(tb),
	}

	if subject.Kind() == spiffe.KindWorkload {
		claims[spiffe.ClaimInstance] = 1
		if service == spiffe.ServiceWorkloadAPI {
			claims[spiffe.ClaimVouchedAt] = now.Unix()
		}
	}

	return claims
}

// SignToken signs a header and claims of any form with the token key.
func (a *Authority) SignToken(tb testing.TB, header, claims map[string]any) spiffe.Secret {
	tb.Helper()

	return Sign(tb, a.tokenKey.Reveal(), header, claims)
}

// WorkloadToken returns a right token of the workload with this ID for this service.
func (a *Authority) WorkloadToken(tb testing.TB, id string, service spiffe.Service) spiffe.Secret {
	tb.Helper()

	subject, err := spiffe.WorkloadID(a.Domain, id)
	check(tb, err)

	return a.SignToken(tb, a.TokenHeader(), a.TokenClaims(tb, subject, service))
}

// JoinToken returns a right join token with this ID.
func (a *Authority) JoinToken(tb testing.TB, id string) spiffe.Secret {
	tb.Helper()

	subject, err := spiffe.WorkerTokenID(a.Domain, id)
	check(tb, err)

	return a.SignToken(tb, a.TokenHeader(), a.TokenClaims(tb, subject, spiffe.ServiceWorkerAPI))
}

// AFToken returns a right af sign-in token with this ID.
func (a *Authority) AFToken(tb testing.TB, id string) spiffe.Secret {
	tb.Helper()

	subject, err := spiffe.AFTokenID(a.Domain, id)
	check(tb, err)

	return a.SignToken(tb, a.TokenHeader(), a.TokenClaims(tb, subject, spiffe.ServiceAFAPI))
}

// StatementHeader returns the header of a right statement of a worker.
func StatementHeader() map[string]any {
	return map[string]any{algorithmField: spiffe.Algorithm, "typ": spiffe.StatementType}
}

// Sign signs a header and claims of any form. A key of bytes is a shared secret, and
// signs with HS256. Any other signs with ES256, whatever the header's alg says. Make
// right statements with [spiffe.SignStatement].
func Sign(tb testing.TB, key crypto.PrivateKey, header, claims map[string]any) spiffe.Secret {
	tb.Helper()

	algorithm := jose.ES256
	if _, shared := key.([]byte); shared {
		algorithm = jose.HS256
	}

	options := new(jose.SignerOptions)

	for name, value := range header {
		if name != algorithmField {
			options.WithHeader(jose.HeaderKey(name), value)
		}
	}

	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: key}, options)
	check(tb, err)

	token, err := jwt.Signed(signer).Claims(claims).Serialize()
	check(tb, err)

	return spiffe.NewSecret(token)
}

// Unsigned returns a header and claims with an empty signature, as alg none has.
func Unsigned(tb testing.TB, header, claims map[string]any) spiffe.Secret {
	tb.Helper()

	encode := func(fields map[string]any) string {
		data, err := json.Marshal(fields)
		check(tb, err)

		return base64.RawURLEncoding.EncodeToString(data)
	}

	return spiffe.NewSecret(encode(header) + "." + encode(claims) + ".")
}

// Bearer returns the Authorization header that carries a proof.
func Bearer(proof spiffe.Secret) spiffe.Secret {
	return spiffe.NewSecret("Bearer " + proof.Reveal())
}

// NewKey returns a new P-256 key, such as a worker's lasting key, and its public half.
func NewKey(tb testing.TB) (spiffe.Key, crypto.PublicKey) {
	tb.Helper()

	public, private, err := generator.NewSigningKey(jose.ES256, 0)
	check(tb, err)

	return spiffe.NewKey(private), public
}

// NewCertificateRequest returns a certificate request in PEM for a new key.
func NewCertificateRequest(tb testing.TB) spiffe.Secret {
	tb.Helper()

	key, _ := NewKey(tb)
	der, err := x509.CreateCertificateRequest(
		rand.Reader, new(x509.CertificateRequest), key.Reveal(),
	)
	check(tb, err)

	block := new(pem.Block)
	block.Type, block.Bytes = "CERTIFICATE REQUEST", der

	return spiffe.NewSecret(string(pem.EncodeToMemory(block)))
}

func sign(
	tb testing.TB, template, parent *x509.Certificate, public crypto.PublicKey, key spiffe.Key,
) *x509.Certificate {
	tb.Helper()

	der, err := x509.CreateCertificate(rand.Reader, template, parent, public, key.Reveal())
	check(tb, err)

	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		tb.Fatal(err)
	}

	return certificate
}

// random returns a text that no other call returns.
func random(tb testing.TB) string {
	tb.Helper()

	const hexadecimal = 16

	return serial(tb).Text(hexadecimal)
}

func serial(tb testing.TB) *big.Int {
	tb.Helper()

	const bits = 127

	number, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), bits))
	check(tb, err)

	return number
}

func uris(tb testing.TB, values ...string) []*url.URL {
	tb.Helper()

	parsed := make([]*url.URL, 0, len(values))

	for _, value := range values {
		uri, err := url.Parse(value)
		check(tb, err)

		parsed = append(parsed, uri)
	}

	return parsed
}

func check(tb testing.TB, err error) {
	tb.Helper()

	if err != nil {
		tb.Fatal(err)
	}
}
