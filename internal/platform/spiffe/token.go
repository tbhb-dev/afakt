// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import (
	"crypto"
	"math"
	"time"

	"github.com/spiffe/go-spiffe/v2/bundle/jwtbundle"
	"github.com/spiffe/go-spiffe/v2/svid/jwtsvid"
)

// TokenKeys finds the public key of the server's token key with this kid.
type TokenKeys func(keyID string) (crypto.PublicKey, bool)

// WorkloadToken is what a workload's token says, after steps 1 to 5 of its checks.
// The caller still has to check the instance against the server's records.
type WorkloadToken struct {
	Subject  ID
	Instance uint64
	Expiry   time.Time
	// ID is the jti, for records only.
	ID string
	// VouchedAt is zero in a token without the claim, which is then too old to renew.
	VouchedAt time.Time
}

// JoinToken is what a join token says. The caller still has to check the worker's
// statement, and then the server's record of the token.
type JoinToken struct {
	Subject ID
	Expiry  time.Time
	// ID is the jti, for records only.
	ID string
}

// AFToken is what an af sign-in token says. The caller still has to check the server's
// record of the token.
type AFToken struct {
	Subject ID
	Expiry  time.Time
	// ID is the jti, for records only.
	ID string
}

// CheckWorkloadToken runs steps 1 to 5 of the checks of a workload's token on the
// Authorization header of a route of this service.
func CheckWorkloadToken(
	authorization Secret, domain TrustDomain, service Service, keys TokenKeys,
) (WorkloadToken, error) {
	// The worker API and the af API never take a workload's token.
	if service == ServiceWorkerAPI || service == ServiceAFAPI {
		return WorkloadToken{}, refuse(CheckVerification)
	}

	svid, subject, err := checkToken(authorization, domain, service, KindWorkload, keys)
	if err != nil {
		return WorkloadToken{}, err
	}

	instance, ok := wholeNumber(svid.Claims[ClaimInstance])
	if !ok {
		return WorkloadToken{}, refuse(CheckInstance)
	}

	token := WorkloadToken{
		Subject:   subject,
		Instance:  uint64(instance),
		Expiry:    svid.Expiry,
		ID:        jti(svid),
		VouchedAt: time.Time{},
	}

	if claim, present := svid.Claims[ClaimVouchedAt]; present {
		seconds, ok := wholeNumber(claim)
		if !ok {
			return WorkloadToken{}, refuse(CheckVouchedAt)
		}

		token.VouchedAt = time.Unix(int64(seconds), 0)
	}

	return token, nil
}

// CheckJoinToken runs steps 1 to 4 of the checks of a join token on the
// Authorization header of a join. Step 5 is [CheckJoinStatement].
func CheckJoinToken(authorization Secret, domain TrustDomain, keys TokenKeys) (JoinToken, error) {
	svid, subject, err := checkToken(authorization, domain, ServiceWorkerAPI, KindWorkerToken, keys)
	if err != nil {
		return JoinToken{}, err
	}

	return JoinToken{Subject: subject, Expiry: svid.Expiry, ID: jti(svid)}, nil
}

// CheckAFToken checks the Authorization header of an af sign-in: form, signature with
// expiry and audience af-api, one audience, and subject /af-token/ID.
func CheckAFToken(authorization Secret, domain TrustDomain, keys TokenKeys) (AFToken, error) {
	svid, subject, err := checkToken(authorization, domain, ServiceAFAPI, KindAFToken, keys)
	if err != nil {
		return AFToken{}, err
	}

	return AFToken{Subject: subject, Expiry: svid.Expiry, ID: jti(svid)}, nil
}

// checkToken runs steps 1 to 4: form, signature with expiry and audience, one
// audience, and the kind of subject.
func checkToken(
	authorization Secret, domain TrustDomain, service Service, kind Kind, keys TokenKeys,
) (*jwtsvid.SVID, ID, error) {
	proof, err := bearerProof(authorization)
	if err != nil {
		return nil, ID{}, err
	}

	keyID, err := tokenKeyID(proof)
	if err != nil {
		return nil, ID{}, err
	}

	audience, err := Audience(domain, service)
	if err != nil {
		return nil, ID{}, refuse(CheckVerification)
	}

	authorities := map[string]crypto.PublicKey{}
	if key, ok := keys(keyID); ok {
		authorities[keyID] = key
	}

	// The bundle is for this trust domain only, so a subject of another one has no key.
	svid, err := jwtsvid.ParseAndValidate(
		proof,
		jwtbundle.FromJWTAuthorities(domain.domain, authorities),
		[]string{audience.String()},
	)
	if err != nil {
		// The library's error can quote claims, so it stays here.
		return nil, ID{}, refuse(CheckVerification)
	}

	if len(svid.Audience) != 1 {
		return nil, ID{}, refuse(CheckAudienceCount)
	}

	subject, err := ParseID(svid.ID.String())
	if err != nil || subject.kind != kind || subject.domain != domain {
		return nil, ID{}, refuse(CheckSubject)
	}

	return svid, subject, nil
}

// tokenKeyID checks the form of a token, with its three header fields and nothing
// else, and returns its kid.
func tokenKeyID(proof string) (string, error) {
	fields, err := header(proof)
	if err != nil {
		return "", err
	}

	keyID, ok := fields["kid"].(string)
	if !ok || keyID == "" || len(fields) != 3 || fields["alg"] != Algorithm ||
		fields["typ"] != TokenType {
		return "", refuse(CheckHeader)
	}

	return keyID, nil
}

// wholeNumber reads a claim that's a whole number from 1 up, as far as a number of
// JSON is exact.
func wholeNumber(claim any) (float64, bool) {
	const exact = 1 << 53

	number, ok := claim.(float64)
	if !ok || number < 1 || number > exact || number != math.Trunc(number) {
		return 0, false
	}

	return number, true
}

func jti(svid *jwtsvid.SVID) string {
	id, _ := svid.Claims["jti"].(string)

	return id
}
