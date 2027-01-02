// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const sessionPrefix = "agent_session"

var errInvalidLease = errors.New("session lease needs an owner ID, timestamp, and positive TTL")

// InsertSession records an unowned ACP session.
func (s Store) InsertSession(ctx context.Context, session agents.Session) error {
	key, keyErr := s.db.ID(sessionPrefix, session.SessionID)
	project, projectErr := s.db.ID(projectPrefix, session.ProjectID)

	err := errors.Join(keyErr, projectErr)
	if err != nil {
		return fmt.Errorf("insert agent session: %w", err)
	}

	return s.exec(ctx, "insert agent session",
		`INSERT INTO agent_sessions (id, project_id, created_at, updated_at) VALUES ($1,$2,$3,$3)`,
		key, project, s.db.TimeValue(session.CreatedAt))
}

// GetSession returns one session of the project, or [agents.ErrSessionNotFound].
func (s Store) GetSession(
	ctx context.Context, projectID, sessionID string,
) (agents.Session, error) {
	var none, session agents.Session

	var acpID, ownerID sql.NullString

	var leaseUntil, created database.Time

	project, err := s.db.ID(projectPrefix, projectID)
	if err != nil {
		return none, fmt.Errorf("read agent session: %w", err)
	}

	key, querier, err := s.openSession(ctx, "read agent session", sessionID)
	if err != nil {
		return none, err
	}

	const query = `SELECT acp_session_id, owner_id, owner_epoch, owner_lease_until, control_size_bytes,
		output_size_bytes, control_last_seq, output_last_seq, created_at FROM agent_sessions WHERE id=$1 AND project_id=$2`

	sizes := &session.Transcript
	err = querier.QueryRowContext(ctx, query, key, project).Scan(&acpID, &ownerID,
		&session.OwnerEpoch, &leaseUntil, &sizes.ControlSizeBytes, &sizes.OutputSizeBytes,
		&sizes.ControlLastSeq, &sizes.OutputLastSeq, &created)

	if errors.Is(err, sql.ErrNoRows) {
		return none, agents.ErrSessionNotFound
	}

	if err != nil {
		return none, fmt.Errorf("read agent session: %w", err)
	}

	session.SessionID, session.ProjectID = sessionID, projectID
	session.ACPSessionID, session.OwnerID = acpID.String, ownerID.String
	session.OwnerLeaseUntil, session.CreatedAt = leaseUntil.Time, created.Time

	return session, nil
}

// ClaimSession claims ownership of a session when no owner holds a valid lease at now,
// raising owner_epoch in the same statement and returning the new epoch.
func (s Store) ClaimSession(
	ctx context.Context, sessionID, ownerID string, now time.Time, ttl time.Duration,
) (int64, error) {
	if ownerID == "" || now.IsZero() || ttl <= 0 {
		return 0, errInvalidLease
	}

	key, querier, err := s.openSession(ctx, "claim agent session", sessionID)
	if err != nil {
		return 0, err
	}

	stmt := `UPDATE agent_sessions SET owner_id=$1, owner_epoch=owner_epoch+1, owner_lease_until=$2,
		updated_at=` + s.db.Now() + ` WHERE id=$3 AND (owner_id IS NULL OR owner_lease_until<$4) RETURNING owner_epoch`

	var epoch int64

	err = querier.QueryRowContext(ctx, stmt, ownerID,
		s.db.TimeValue(now.Add(ttl)), key, s.db.TimeValue(now)).Scan(&epoch)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, agents.ErrSessionOwned
	}

	if err != nil {
		return 0, fmt.Errorf("claim agent session: %w", err)
	}

	return epoch, nil
}

// RenewSessionLease extends an active lease held by ownerID at epoch.
func (s Store) RenewSessionLease(
	ctx context.Context, sessionID, ownerID string, epoch int64, now time.Time, ttl time.Duration,
) error {
	if ownerID == "" || now.IsZero() || ttl <= 0 {
		return errInvalidLease
	}

	const clause = `owner_lease_until=$2 WHERE id=$1 AND owner_id=$3 AND owner_epoch=$4 AND owner_lease_until>=$5`

	return s.writeSession(ctx, "renew session lease", sessionID, clause,
		s.db.TimeValue(now.Add(ttl)), ownerID, epoch, s.db.TimeValue(now))
}

// ReleaseSession gives up ownership of a session held by ownerID at epoch.
func (s Store) ReleaseSession(ctx context.Context, sessionID, ownerID string, epoch int64) error {
	const clause = `owner_id=NULL, owner_lease_until=NULL WHERE id=$1 AND owner_id=$2 AND owner_epoch=$3`

	return s.writeSession(ctx, "release session", sessionID, clause, ownerID, epoch)
}

// SetACPSessionID records the adapter's session ID, fenced by epoch.
func (s Store) SetACPSessionID(ctx context.Context, sessionID, acpID string, epoch int64) error {
	const clause = `acp_session_id=$2 WHERE id=$1 AND owner_id IS NOT NULL AND owner_epoch=$3`

	return s.writeSession(ctx, "record ACP session ID", sessionID, clause, acpID, epoch)
}

// RecordSessionTranscript records a session's transcript sizes and sequences, fenced by epoch.
func (s Store) RecordSessionTranscript(
	ctx context.Context, sessionID string, epoch int64, log agents.SessionTranscript,
) error {
	const clause = `control_size_bytes=$2, output_size_bytes=$3, control_last_seq=$4,
		output_last_seq=$5 WHERE id=$1 AND owner_id IS NOT NULL AND owner_epoch=$6`

	return s.writeSession(ctx, "record session transcript", sessionID, clause,
		log.ControlSizeBytes, log.OutputSizeBytes, log.ControlLastSeq, log.OutputLastSeq, epoch)
}

func (s Store) openSession(
	ctx context.Context, what, id string,
) (string, *database.Statements, error) {
	key, err := s.db.ID(sessionPrefix, id)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", what, err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", what, err)
	}

	return key, querier, nil
}

func (s Store) writeSession(
	ctx context.Context, what, sessionID, clause string, args ...any,
) error {
	key, querier, err := s.openSession(ctx, what, sessionID)
	if err != nil {
		return err
	}

	stmt := "UPDATE agent_sessions SET updated_at=" + s.db.Now() + ", " + clause + " RETURNING id"
	err = database.WriteOne(querier.QueryRowContext(ctx, stmt, append([]any{key}, args...)...),
		agents.ErrStaleOwner)

	if err == nil || errors.Is(err, agents.ErrStaleOwner) {
		return errors.Join(err)
	}

	return fmt.Errorf("%s: %w", what, err)
}
