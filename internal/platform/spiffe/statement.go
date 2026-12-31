// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import (
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// ErrStatement is the error for a statement that a worker can't sign.
var ErrStatement = errors.New("cannot sign the worker's statement")

// SignStatement makes the statement that a worker signs with its lasting key. The
// subject is the worker's ID at a renewal, and the join token's at a join. The
// certificate request is the text in the body of the same HTTP request, and now is
// the worker's clock.
func SignStatement(key Key, subject ID, certificateRequest Secret, now time.Time) (Secret, error) {
	if subject.kind != KindWorker && subject.kind != KindWorkerToken ||
		certificateRequest.Reveal() == "" {
		return Secret{}, ErrStatement
	}

	audience, err := Audience(subject.domain, ServiceWorkerAPI)
	if err != nil {
		return Secret{}, ErrStatement
	}

	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.ES256, Key: key.Reveal()},
		new(jose.SignerOptions).WithType(StatementType),
	)
	if err != nil {
		return Secret{}, ErrStatement
	}

	claims := map[string]any{
		"iss":                       subject.String(),
		"sub":                       subject.String(),
		"aud":                       []string{audience.String()},
		"exp":                       jwt.NewNumericDate(now.Add(StatementLifetime)),
		ClaimCertificateRequestHash: requestHash(certificateRequest),
	}

	statement, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		return Secret{}, ErrStatement
	}

	return NewSecret(statement), nil
}

// ReadJoinToken returns the subject of a join token, for the worker that signs a
// statement with it. It checks no signature and no time, because only the server can
// check the one, and the worker's clock may differ.
func ReadJoinToken(token Secret, domain TrustDomain) (ID, error) {
	_, err := tokenKeyID(token.Reveal())
	if err != nil {
		return ID{}, err
	}

	_, claims, err := unverified(token.Reveal())
	if err != nil {
		return ID{}, err
	}

	subject, err := ParseID(claims.Subject)
	if err != nil || subject.kind != KindWorkerToken || subject.domain != domain {
		return ID{}, refuse(CheckSubject)
	}

	return subject, nil
}

// CheckRenewalStatement checks the statement in the Authorization header of a
// renewal, and returns the worker. lastingKey returns the public key that the worker
// of the subject registered at its join. Its error comes back wrapped. The caller has
// not heard of the subject until the signature is right, so lastingKey changes nothing.
func CheckRenewalStatement(
	authorization Secret,
	domain TrustDomain,
	lastingKey func(worker ID) (crypto.PublicKey, error),
	certificateRequest Secret,
	now time.Time,
) (ID, error) {
	proof, err := bearerProof(authorization)
	if err != nil {
		return ID{}, err
	}

	token, claims, err := readStatement(proof)
	if err != nil {
		return ID{}, err
	}

	worker, err := ParseID(claims.Subject)
	if err != nil || worker.kind != KindWorker || worker.domain != domain ||
		claims.Issuer != claims.Subject {
		return ID{}, refuse(CheckSubject)
	}

	key, err := lastingKey(worker)
	if err != nil {
		return ID{}, fmt.Errorf("find the worker's lasting key: %w", err)
	}

	err = verifyStatement(token, key, domain, certificateRequest, now)
	if err != nil {
		return ID{}, err
	}

	return worker, nil
}

// CheckJoinStatement is step 5 of the checks of a join: the statement in the body
// is signed with the lasting key beside it, its subject is the join token's, and it
// has the hash of the certificate request.
func CheckJoinStatement(
	statement Secret,
	token JoinToken,
	lastingKey crypto.PublicKey,
	certificateRequest Secret,
	now time.Time,
) error {
	parsed, claims, err := readStatement(statement.Reveal())
	if err != nil {
		return err
	}

	if token.Subject.kind != KindWorkerToken || claims.Subject != token.Subject.String() ||
		claims.Issuer != claims.Subject {
		return refuse(CheckSubject)
	}

	return verifyStatement(parsed, lastingKey, token.Subject.domain, certificateRequest, now)
}

// readStatement checks the form and the header of a statement, and returns its claims
// without a check of the signature.
func readStatement(proof string) (*jwt.JSONWebToken, jwt.Claims, error) {
	fields, err := header(proof)
	if err != nil {
		return nil, jwt.Claims{}, err
	}

	if len(fields) != 2 || fields["alg"] != Algorithm || fields["typ"] != StatementType {
		return nil, jwt.Claims{}, refuse(CheckHeader)
	}

	return unverified(proof)
}

func unverified(proof string) (*jwt.JSONWebToken, jwt.Claims, error) {
	token, err := jwt.ParseSigned(proof, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		return nil, jwt.Claims{}, refuse(CheckForm)
	}

	var claims jwt.Claims

	err = token.UnsafeClaimsWithoutVerification(&claims)
	if err != nil {
		return nil, jwt.Claims{}, refuse(CheckForm)
	}

	return token, claims, nil
}

func verifyStatement(
	token *jwt.JSONWebToken,
	key crypto.PublicKey,
	domain TrustDomain,
	certificateRequest Secret,
	now time.Time,
) error {
	var (
		claims   jwt.Claims
		others   map[string]any
		expected jwt.Expected
	)

	err := token.Claims(key, &claims, &others)
	if err != nil {
		return refuse(CheckSignature)
	}

	if claims.Expiry == nil ||
		claims.ValidateWithLeeway(expected.WithTime(now), jwt.DefaultLeeway) != nil {
		return refuse(CheckExpiry)
	}

	audience, err := Audience(domain, ServiceWorkerAPI)
	if err != nil || !slices.Equal(claims.Audience, jwt.Audience{audience.String()}) {
		return refuse(CheckAudience)
	}

	if certificateRequest.Reveal() == "" ||
		others[ClaimCertificateRequestHash] != requestHash(certificateRequest) {
		return refuse(CheckCertificateRequest)
	}

	return nil
}

func requestHash(certificateRequest Secret) string {
	sum := sha256.Sum256([]byte(certificateRequest.Reveal()))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}
