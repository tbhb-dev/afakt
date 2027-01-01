// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import "strings"

// Check is one of the checks of a proof.
type Check string

// The checks. A refusal names the first one that failed.
const (
	// CheckForm is the size and the shape of a token or a statement.
	CheckForm Check = "form"
	// CheckHeader is the fields of the header, such as typ and alg.
	CheckHeader Check = "header"
	// CheckVerification is a token's signature, expiry, and audience, which the
	// library checks in one call.
	CheckVerification Check = "signature, expiry, or audience"
	// CheckAudienceCount is that a token has exactly one audience.
	CheckAudienceCount Check = "number of audiences"
	// CheckSubject is whom a proof names.
	CheckSubject Check = "subject"
	// CheckInstance is the number of a workload's instance.
	CheckInstance Check = "instance"
	// CheckVouchedAt is the time when a worker last vouched for a supervisor.
	CheckVouchedAt Check = "vouched_at"
	// CheckSignature is a statement's signature.
	CheckSignature Check = "signature"
	// CheckExpiry is the end of a statement, or of a connection's certificate.
	CheckExpiry Check = "expiry"
	// CheckAudience is a statement's audience.
	CheckAudience Check = "audience"
	// CheckCertificateRequest is the hash of the certificate request.
	CheckCertificateRequest Check = "certificate request hash"
	// CheckCertificate is a certificate and its authority.
	CheckCertificate Check = "certificate"
	// CheckKey is that a certificate is for the key that asked for it.
	CheckKey Check = "public key"
	// CheckNoCertificate is that a connection has a certificate at all.
	CheckNoCertificate Check = "missing certificate"
	// CheckProtocol is that a connection is for HTTP/2.
	CheckProtocol Check = "protocol"
)

// RefusalError says which check refused a proof. It never quotes a token, a
// statement, or a certificate request.
type RefusalError struct {
	Check Check
	// Only a certificate's refusal has a cause, because certificates aren't secrets.
	cause error
}

// Error names the check.
func (e *RefusalError) Error() string {
	text := "proof refused by the check of its " + string(e.Check)
	if e.cause != nil {
		text += ": " + e.cause.Error()
	}

	return text
}

// Rule names the check in lowercase words with dashes, as an audit record takes it.
func (e *RefusalError) Rule() string {
	words := strings.NewReplacer(",", "", " ", "-", "_", "-")

	return words.Replace(string(e.Check))
}

// Unwrap returns why the library refused a certificate, or nil.
func (e *RefusalError) Unwrap() error { return e.cause }

func refuse(check Check) error { return &RefusalError{Check: check, cause: nil} }
