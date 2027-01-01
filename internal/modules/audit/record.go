// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package audit

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
)

// Record is what a module logs. It never holds the value of a secret. Fields that don't
// belong to the action are empty.
type Record struct {
	Action   Action
	SecretID string
	Version  uint64
	Actor    string // Who asked for a change.

	// Claims are what the request said about the agent that sent it.
	Claims []agentheader.Claim //exhaustruct:optional

	// A grant.
	GrantID, Part, Purpose, LaunchID string

	// Workers and their certificates, as RFC 0023 has them.
	WorkerID, WorkerTokenID string
	Name                    string // The worker's.
	Address                 string // The caller's IP address.
	KeySHA256               string // Of a worker's lasting public key, in hexadecimal.
	Serial                  string // Of a certificate, in hexadecimal.

	// A sign-in token of af or a sign-in, as RFC 0027 has them.
	AFTokenID, AFID string
	AFKind          string    // The kind of the verified sign-in.
	Computer        string    // The computer's name.
	ExpiresAt       time.Time // When the token ends.
	Proof, Route    string    // The form of proof and the registered route pattern.

	// A token for a workload's instance.
	WorkloadInstanceID string
	TokenJTI           string // Its jti, which says nothing about the token.

	// A refusal has the rule that refused it, and how many refusals of the same rule
	// and address it stands for.
	Rule  string
	Count uint64
}

// Entry is a record as the log gives it back, with the time of writing.
type Entry struct {
	Record

	At time.Time
}

// Query selects entries of the log. A zero field doesn't restrict.
type Query struct {
	SecretID    string
	From, Until time.Time // From is included, Until isn't.
}

// Writer stores records. A store of the log implements it.
type Writer interface {
	// Write stores r according to r.Action.Kind, as described in
	// docs/src/content/docs/knowledge/engineering/architecture/audit/writing.md:
	//
	//   - Change: writes in the transaction that ctx carries, together with the
	//     database change (a long list splits into parts in that same transaction).
	//     It refuses a Change record when ctx carries no transaction so a wrong
	//     context can't split a change from its record. Nothing is durable until
	//     that transaction commits; if writing fails, neither the change nor the
	//     record happens, and the caller fails with audit-unavailable.
	//   - After: runs after the effect has already happened. When the action also
	//     changes the database, the record goes in the same transaction as that
	//     database change; otherwise (for example, audit.read) it is written on its
	//     own. Nothing needs to be durable before the effect. If the record can't be
	//     stored, the effect stands: a caller with an unsaved database change gets
	//     not-saved, and the server keeps both to retry (up to its in-memory limit,
	//     past which it records audit.gap).
	//   - HandOver: writes in its own committed transaction, durable on disk
	//     (confirmed by the system, not merely accepted), before returning, so the
	//     effect starts only after the record is durable. It must not wait on an
	//     uncommitted transaction in ctx. If the record can't be written, it fails
	//     with audit-unavailable and the hand-over doesn't happen.
	//   - Act: an act has two records, an intent and an outcome. The intent is
	//     written like HandOver: in its own committed transaction, durable on disk
	//     before the external effect starts, failing with audit-unavailable if it
	//     can't be written. The outcome is written after the effect, on its own; a
	//     failure to write the outcome never holds anything up and the effect stands.
	//
	// SQLite has one writer, and a transaction holds it from its start. There a
	// HandOver, and the intent of an Act, can't commit while ctx carries an open
	// transaction, so the store refuses them: log them before it.
	//
	// Refusals are not an Action.Kind; a record with a Rule is one. They are written
	// after the refusal regardless of the action's kind, as After is, and if writing
	// fails the request is refused anyway.
	Write(ctx context.Context, r Record) error
}

// Reader answers questions about the log.
type Reader interface {
	// Has reports whether the log has a record of the action for the secret.
	Has(ctx context.Context, action Action, secretID string) (bool, error)
	// Read returns the entries that q selects, in the order in which they were written.
	Read(ctx context.Context, q Query) ([]Entry, error)
}
