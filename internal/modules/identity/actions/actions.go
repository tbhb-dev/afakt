// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package actions declares what the audit log records about identities.
package actions

import "go.tbhb.dev/afakt/internal/modules/audit"

// CertificateIssued is the action of giving a party its certificate for the proof of
// its lasting key. A renewal with a certificate has no record.
func CertificateIssued() audit.Action {
	return audit.Action{Name: "certificates.issue", Kind: audit.HandOver}
}

// CertificateChecked is the action of checking a certificate that a party shows. Only a
// refusal of one that the server didn't issue has a record.
func CertificateChecked() audit.Action {
	return audit.Action{Name: "certificates.check", Kind: audit.After}
}

// TokenReissued is the action of giving a worker a token for an instance that it has
// claimed, for the instance's supervisor. An ordinary renewal has no record.
func TokenReissued() audit.Action {
	return audit.Action{Name: "workload-tokens.reissue", Kind: audit.HandOver}
}

// AFTokenCreated is the action of making a token that signs af in.
func AFTokenCreated() audit.Action {
	return audit.Action{Name: "auth-tokens.create", Kind: audit.Change}
}

// AFTokenDeleted is the action of ending a sign-in token that nobody has used.
func AFTokenDeleted() audit.Action {
	return audit.Action{Name: "auth-tokens.delete", Kind: audit.After}
}

// AFSignInEnded is the action of ending a sign-in of af.
func AFSignInEnded() audit.Action {
	return audit.Action{Name: "auth.delete", Kind: audit.After}
}

// AFSignedIn is the action of exchanging a sign-in token for a certificate of af, also
// when the exchange repeats.
func AFSignedIn() audit.Action {
	return audit.Action{Name: "auth.login", Kind: audit.Change}
}

// AFRequest records a certificate-authenticated request on the af API.
func AFRequest() audit.Action {
	return audit.Action{Name: "af-api.request", Kind: audit.HandOver}
}

// All returns every action of identities.
func All() []audit.Action {
	return []audit.Action{
		CertificateIssued(), CertificateChecked(), TokenReissued(),
		AFTokenCreated(), AFTokenDeleted(), AFSignInEnded(), AFSignedIn(), AFRequest(),
	}
}
