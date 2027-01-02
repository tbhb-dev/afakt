// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import "time"

// All lifetimes of identities, from RFC 0023 and RFC 0027. None is a setting.
const (
	// JoinTokenLifetime is how long a join token works.
	JoinTokenLifetime = 5 * time.Minute
	// AFTokenLifetime is how long an af sign-in token works.
	AFTokenLifetime = 5 * time.Minute
	// StatementLifetime is how long a worker's signed statement works.
	StatementLifetime = 10 * time.Minute
	// CertificateLifetime is how long after its issue the certificate of the server, a
	// worker or a workload ends.
	CertificateLifetime = time.Hour
	// AFCertificateLifetime is how long after its issue the certificate of an af sign-in ends.
	AFCertificateLifetime = 24 * time.Hour
	// CertificateBackdate is how long before its issue such a certificate starts, because
	// a worker's clock can be behind the server's.
	CertificateBackdate = 10 * time.Minute
	// WorkloadAPITokenLifetime is how long a token for the workload API works; it's
	// 24 hours instead of 15 minutes because no supervisor renews its token yet.
	WorkloadAPITokenLifetime = 24 * time.Hour
	// TokenLifetime is how long a token for the API or the models works.
	TokenLifetime = 5 * time.Minute
	// SupervisorRenewalLimit is how long a supervisor can renew without its worker.
	SupervisorRenewalLimit = 24 * time.Hour
	// ClockLeeway is the difference of clocks that a token's check allows.
	ClockLeeway = time.Minute
	// AuthorityBackdate is how long before its creation the authority's certificate starts,
	// so that no other certificate starts sooner.
	AuthorityBackdate = 24 * time.Hour
	// AuthorityYears is how long the authority's certificate lasts.
	AuthorityYears = 10
	// TokenKeyLifetime is how long a token key signs, also over restarts. If the server
	// can't make another, the key signs for a second such time.
	TokenKeyLifetime = 24 * time.Hour
	// TokenKeyGrace is how much longer the tokens of the key before still count; it's
	// 25 hours instead of one hour because no supervisor renews its token yet.
	TokenKeyGrace = 25 * time.Hour
)
