// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// The prefixes of the IDs that a record has.
const (
	secretPrefix, grantPrefix, launchPrefix = "secret", "grant", "agent_launch"
	workerPrefix, workerTokenPrefix         = "worker", "worker_token"
	instancePrefix                          = "workload_instance"
	afTokenPrefix                           = "af_token"
)

var (
	errKind         = errors.New("unknown kind of audit action")
	errEncodeClaims = errors.New("encode audit claims")
	errDecodeClaims = errors.New("decode audit claims")
	// A transaction on SQLite has the database's only write lock from its start.
	errWouldWait = errors.New("this record has to commit before the open transaction ends, " +
		"which SQLite can't do: log it before the transaction")
)

// Write stores a record as the kind of its action says, see [audit.Writer]. A failure in
// the caller's transaction rolls that transaction back, also when the caller handles the
// error, so that no change commits without its record.
//
// SQLite has one writer. There a hand-over and an act are refused inside a transaction,
// so log them before it.
func (s *Store) Write(ctx context.Context, record audit.Record) error {
	var err error

	kind := record.Action.Kind
	if record.Rule != "" {
		kind = audit.After // A refusal is written after it, whatever the action.
	}

	switch kind {
	case audit.Change:
		err = s.join(ctx, record)
	case audit.After:
		_, none := database.ForAudit(ctx)
		if none != nil {
			err = s.alone(ctx, record)
		} else {
			err = s.join(ctx, record)
		}
	case audit.HandOver, audit.Act:
		err = s.alone(ctx, record)
	default:
		err = fmt.Errorf("%w: %q", errKind, kind)
	}

	if err != nil {
		return fmt.Errorf("write audit record: %w", err)
	}

	return nil
}

// join writes in the caller's transaction, whichever module opened it.
func (s *Store) join(ctx context.Context, record audit.Record) error {
	transaction, err := database.ForAudit(ctx)
	if err != nil {
		return fmt.Errorf("join the change: %w", err)
	}

	err = s.insert(ctx, transaction, record)
	if err != nil {
		// A nested call that fails ends the open transaction, also another module's. The
		// platform has no other way for the log to do that.
		_ = s.db.InTx(ctx, func(context.Context) error { return err })
	}

	return err
}

// ends is what a context says about its own end.
type ends interface {
	Deadline() (time.Time, bool)
	Done() <-chan struct{}
	Err() error
}

// outside is a context that ends with another one and has none of its values, so that the
// database finds no transaction in it.
type outside struct{ ends }

func apart(ctx context.Context) context.Context { return outside{ctx} }

// Value implements [context.Context].
func (outside) Value(any) any { return nil }

// alone commits a record in a transaction of its own, before it returns.
func (s *Store) alone(ctx context.Context, record audit.Record) error {
	// SQLite is the database whose reads can't lock a row, because its transactions hold
	// the one write lock. A second one would wait for the caller's, which waits for it.
	postgres := s.db.ForUpdate() != ""

	_, none := database.ForAudit(ctx)
	if none == nil && !postgres {
		return errWouldWait
	}

	return errors.Join(s.db.InTx(apart(ctx), func(ctx context.Context) error {
		transaction, err := s.db.Tx(ctx)
		if err != nil {
			return fmt.Errorf("begin: %w", err)
		}

		if postgres {
			// A role can stop commits from waiting for the disk.
			const durable = `SELECT set_config('synchronous_commit', 'on', true)
				WHERE current_setting('synchronous_commit') = 'off'`

			_, err = transaction.ExecContext(ctx, durable)
			if err != nil {
				return fmt.Errorf("wait for the disk: %w", err)
			}
		}

		return s.insert(ctx, transaction, record)
	}))
}

const insertRecord = `INSERT INTO audit_events
	(action, kind, secret_id, version, actor, grant_id, part, purpose, launch_id,
	worker_id, worker_token_id, name, address, key_sha256, serial, rule, count,
	workload_instance_id, token_jti, af_sign_in_id, computer_name, af_token_id, expires_at,
	claims, af_kind, proof, route)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,
	$22,$23,$24,$25,$26,$27)`

func (s *Store) insert(
	ctx context.Context, transaction database.Querier, record audit.Record,
) error {
	secret, secretErr := s.db.OptionalID(secretPrefix, record.SecretID)
	grant, grantErr := s.db.OptionalID(grantPrefix, record.GrantID)
	launch, launchErr := s.db.OptionalID(launchPrefix, record.LaunchID)
	worker, workerErr := s.db.OptionalID(workerPrefix, record.WorkerID)
	token, tokenErr := s.db.OptionalID(workerTokenPrefix, record.WorkerTokenID)
	instance, instanceErr := s.db.OptionalID(instancePrefix, record.WorkloadInstanceID)
	afToken, afTokenErr := s.db.OptionalID(afTokenPrefix, record.AFTokenID)

	err := errors.Join(
		secretErr, grantErr, launchErr, workerErr, tokenErr, instanceErr, afTokenErr,
	)
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}

	claims, err := json.Marshal(record.Claims, json.FormatNilSliceAsNull(true))
	if err != nil {
		return errEncodeClaims
	}

	_, err = transaction.ExecContext(
		ctx,
		insertRecord,
		record.Action.Name,
		record.Action.Kind,
		secret,
		// Only a record of a secret has a version, and it always has one.
		sql.Null[uint64]{V: record.Version, Valid: secret.Valid || record.Version != 0},
		database.Optional(record.Actor),
		grant,
		database.Optional(record.Part),
		database.Optional(record.Purpose),
		launch,
		worker,
		token,
		database.Optional(record.Name),
		database.Optional(record.Address),
		database.Optional(record.KeySHA256),
		database.Optional(record.Serial),
		database.Optional(record.Rule),
		sql.Null[uint64]{V: record.Count, Valid: record.Count != 0},
		instance,
		database.Optional(record.TokenJTI),
		database.Optional(record.AFID),
		database.Optional(record.Computer),
		afToken,
		s.db.TimeValue(record.ExpiresAt),
		string(claims),
		database.Optional(record.AFKind),
		database.Optional(record.Proof),
		database.Optional(record.Route),
	)
	if err != nil {
		return fmt.Errorf("insert: %w", err)
	}

	return nil
}

// Has reports whether the log has a record of the action for the secret. Another module's
// open transaction can't ask, as with any store.
func (s *Store) Has(ctx context.Context, action audit.Action, secretID string) (bool, error) {
	key, err := s.db.ID(secretPrefix, secretID)
	if err != nil {
		return false, fmt.Errorf("read audit log: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return false, fmt.Errorf("read audit log: %w", err)
	}

	var found bool

	const query = `SELECT EXISTS
		(SELECT 1 FROM audit_events WHERE secret_id=$1 AND action=$2)`

	err = querier.QueryRowContext(ctx, query, key, action.Name).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("read audit log: %w", err)
	}

	return found, nil
}

// Read returns the entries that the query selects, in the order in which they were written.
func (s *Store) Read(ctx context.Context, wanted audit.Query) ([]audit.Entry, error) {
	statement, values, err := s.query(wanted)
	if err != nil {
		return nil, fmt.Errorf("read audit log: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("read audit log: %w", err)
	}

	rows, err := querier.QueryContext(ctx, statement, values...)
	if err != nil {
		return nil, fmt.Errorf("read audit log: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var entries []audit.Entry

	for rows.Next() {
		entry, err := s.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("read audit entry: %w", err)
		}

		entries = append(entries, entry)
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read audit log: %w", err)
	}

	return entries, nil
}

// query is the statement for the entries that wanted selects, with its values.
func (s *Store) query(wanted audit.Query) (string, []any, error) {
	var (
		conditions []string
		values     []any
	)

	where := func(condition string, value any) {
		values = append(values, value)
		conditions = append(conditions, condition+"$"+strconv.Itoa(len(values)))
	}

	if wanted.SecretID != "" {
		key, err := s.db.ID(secretPrefix, wanted.SecretID)
		if err != nil {
			return "", nil, fmt.Errorf("select a secret: %w", err)
		}

		where("secret_id=", key)
	}

	if !wanted.From.IsZero() {
		where("created_at>=", s.db.TimeValue(wanted.From))
	}

	if !wanted.Until.IsZero() {
		where("created_at<", s.db.TimeValue(wanted.Until))
	}

	statement := `SELECT action, kind, secret_id, version, actor, grant_id, part, purpose,
		launch_id, worker_id, worker_token_id, name, address, key_sha256, serial, rule, count,
		workload_instance_id, token_jti, af_sign_in_id, computer_name, af_token_id, expires_at,
		claims, af_kind, proof, route, created_at FROM audit_events`
	if len(conditions) > 0 {
		statement += " WHERE " + strings.Join(conditions, " AND ")
	}

	// The plus keeps SQLite from walking the whole table in order instead of finding the
	// rows through the index of a condition.
	return statement + " ORDER BY +sequence", values, nil
}

func (s *Store) scan(rows *sql.Rows) (audit.Entry, error) {
	var (
		entry                                       audit.Entry
		secret, actor, grant, part, purpose, launch sql.NullString
		worker, token, name, address, key           sql.NullString
		serial, rule, instance, jti                 sql.NullString
		afToken, signIn, computer                   sql.NullString
		afKind, proof, route                        sql.NullString
		version, count                              sql.Null[uint64]
		created, expires                            database.Time
		claims                                      []byte
	)

	err := rows.Scan(&entry.Action.Name, &entry.Action.Kind, &secret, &version, &actor,
		&grant, &part, &purpose, &launch, &worker, &token, &name, &address, &key, &serial,
		&rule, &count, &instance, &jti, &signIn, &computer, &afToken, &expires, &claims,
		&afKind, &proof, &route, &created)
	if err != nil {
		return audit.Entry{}, fmt.Errorf("scan: %w", err)
	}

	if json.Unmarshal(claims, &entry.Claims) != nil {
		return audit.Entry{}, errDecodeClaims
	}

	public := func(prefix string, kept sql.NullString, problems *error) string {
		if !kept.Valid {
			return ""
		}

		identifier, err := s.db.PublicID(prefix, kept.String)
		*problems = errors.Join(*problems, err)

		return identifier
	}

	var problems error

	entry.SecretID = public(secretPrefix, secret, &problems)
	entry.GrantID = public(grantPrefix, grant, &problems)
	entry.LaunchID = public(launchPrefix, launch, &problems)
	entry.WorkerID = public(workerPrefix, worker, &problems)
	entry.WorkerTokenID = public(workerTokenPrefix, token, &problems)
	entry.WorkloadInstanceID = public(instancePrefix, instance, &problems)
	entry.AFTokenID = public(afTokenPrefix, afToken, &problems)
	entry.AFID, entry.Computer, entry.ExpiresAt = signIn.String, computer.String, expires.Time
	entry.AFKind, entry.Proof, entry.Route = afKind.String, proof.String, route.String
	entry.TokenJTI = jti.String

	entry.Version, entry.Count = version.V, count.V
	entry.Actor, entry.Part, entry.Purpose = actor.String, part.String, purpose.String
	entry.Name, entry.Address, entry.KeySHA256 = name.String, address.String, key.String
	entry.Serial, entry.Rule = serial.String, rule.String
	entry.At = created.Time

	return entry, problems
}
