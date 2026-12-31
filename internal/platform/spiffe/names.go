// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import "time"

// The names that the server, which signs, and the programs that check or sign a
// statement have to agree on. The standard claims are sub, aud, iat, exp, jti and iss.
const (
	// ClaimInstance is the number of a workload's instance, a whole number from 1 up.
	// A join token has none.
	ClaimInstance = "https://afakt.internal/instance"

	// ClaimVouchedAt is the time when a worker last vouched for a supervisor, in
	// seconds since 1970 as exp. A token for the workload API has it.
	ClaimVouchedAt = "https://afakt.internal/vouched_at"

	// ClaimCertificateRequestHash binds a worker's statement to one certificate request.
	ClaimCertificateRequestHash = "csr_sha256"

	// Algorithm signs every token and statement.
	Algorithm = "ES256"

	// TokenType is the typ of a token's header.
	TokenType = "JWT"

	// StatementType is the typ of a worker's signed statement.
	StatementType = "afakt-worker-statement+jwt"

	// StatementLifetime is how long a worker's statement works, by the worker's clock.
	// The worker signs it, so it's here and not with the server's lifetimes.
	StatementLifetime = 10 * time.Minute

	// MaxProofBytes is the longest token or statement that gets a look.
	MaxProofBytes = 4 << 10
)
