// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	// tokenKeyPrefix starts the name of each token key among the server's keys, before its
	// key ID. No other key of the server can have it.
	tokenKeyPrefix = "token-"
	// changeRetry is how long the server waits after a change of the token key failed.
	changeRetry = time.Minute
	// longestSigning is how long a key signs if no change works.
	longestSigning = 2 * identity.TokenKeyLifetime
)

// tokenKey is a key that signs tokens, or signed them.
type tokenKey struct {
	identity.TokenKey

	public crypto.PublicKey // Nil if the row's doesn't parse.
}

// tokenKeys are the token keys of a running server.
type tokenKeys struct {
	// all has the public halves, the newest first. Only the first one signs.
	all     []tokenKey
	private secrets.Bytes // Of the first one.
	// These are of the last change that failed. A row of unsure can be in the database.
	failure error
	retryAt time.Time
	unsure  string
}

// TokenKeys returns the public keys that a token can have its signature from, by their
// key IDs: the current one, and each one before for [identity.TokenKeyGrace] after the
// next replaced it.
func (i *Issuer) TokenKeys(ctx context.Context) (map[string]crypto.PublicKey, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	_, err := i.started()
	if err != nil {
		return nil, err
	}

	// A change that fails is no reason to refuse the tokens that exist.
	_ = i.rotate(ctx, i.deps.Now())
	keys := make(map[string]crypto.PublicKey, len(i.tokens.all))

	for _, key := range i.tokens.all {
		if key.public != nil {
			keys[key.ID] = key.public
		}
	}

	return keys, nil
}

// openTokenKeys reads the token keys at a start. The newest one signs on if it's less than
// a day old and the store has its private key. Otherwise, a new one does.
func (i *Issuer) openTokenKeys(ctx context.Context, now time.Time) error {
	rows, err := i.deps.Records.ReadTokenKeys(ctx)
	if err != nil {
		return fmt.Errorf("read the token keys: %w", err)
	}

	var keys tokenKeys

	for _, row := range rows {
		public, err := x509.ParsePKIXPublicKey(row.PublicKey)
		if err != nil {
			public = nil
		}

		keys.all = append(keys.all, tokenKey{row, public})
	}

	usable := false

	if len(keys.all) > 0 && now.Before(keys.all[0].MadeAt.Add(identity.TokenKeyLifetime)) {
		keys.private, usable, err = i.readTokenKey(ctx, keys.all[0])
		if err != nil {
			return err
		}
	}

	i.tokens = keys

	if !usable {
		err = i.changeTokenKey(ctx, now)
		if err != nil {
			return err
		}
	} else {
		i.cleanUpKeys(ctx)
	}

	i.deleteEndedRows(ctx, now)

	return nil
}

// readTokenKey returns the private key of a row. It says false, without an error, if the
// server has to make a new one: the store has no key of this name, or not the row's.
func (i *Issuer) readTokenKey(ctx context.Context, row tokenKey) (secrets.Bytes, bool, error) {
	var none secrets.Bytes

	private, err := i.deps.Keys.ReadServerKey(ctx, tokenKeyPrefix+row.ID)

	switch {
	case errors.Is(err, secrets.ErrSecretNotFound):
		i.deps.Log.WarnContext(ctx, "the secret store has no private key of the token key",
			"key_id", row.ID)

		return none, false, nil
	case err != nil:
		return none, false, fmt.Errorf("read the token key: %w", keyError(err))
	}

	signer, err := i.deps.PKI.Signer(private)
	if own := err == nil && signer != nil && fits(signer, row.public); !own {
		i.deps.Log.WarnContext(ctx, "the secret store has another key than the token key",
			"key_id", row.ID)

		return none, false, nil
	}

	return private, true, nil
}

// rotate changes the token key once it's a day old. A change that fails leaves the current
// one to sign for a second day. The caller has the mutex.
func (i *Issuer) rotate(ctx context.Context, now time.Time) error {
	defer i.deleteEndedRows(ctx, now)

	current := i.tokens.all[0]
	if now.Before(current.MadeAt.Add(identity.TokenKeyLifetime)) {
		return nil
	}

	if !now.Before(i.tokens.retryAt) {
		err := i.changeTokenKey(ctx, now)
		if err == nil {
			return nil
		}

		i.deps.Log.WarnContext(ctx, "the token key didn't change", "key_id", current.ID,
			"error", err)
		i.tokens.failure, i.tokens.retryAt = err, now.Add(changeRetry)
	}

	if now.Before(current.MadeAt.Add(longestSigning)) {
		return nil
	}

	return i.tokens.failure
}

// changeTokenKey makes a new token key: the private key goes into the store, then the row
// into the database, and then it signs. The caller has the mutex.
func (i *Issuer) changeTokenKey(ctx context.Context, now time.Time) error {
	err := i.deps.Lock.Held(ctx)
	if err != nil {
		return fmt.Errorf("change the token key: %w", err)
	}

	// A change that got no answer for its row can have left it. Its private key stays as
	// long as the row does.
	if i.tokens.unsure != "" {
		err = i.deps.Records.DeleteTokenKey(ctx, i.tokens.unsure)
		if err != nil {
			return fmt.Errorf("change the token key: %w", err)
		}

		i.tokens.unsure = ""
	}

	i.cleanUpKeys(ctx)

	made, private, err := i.newTokenKey(ctx, now)
	if err != nil {
		return fmt.Errorf("change the token key: %w", err)
	}

	// The store can have waited for a person, and another server can have the lock now.
	err = i.deps.Lock.Held(ctx)
	if err != nil {
		return fmt.Errorf("change the token key: %w", err)
	}

	err = i.deps.Records.InsertTokenKey(ctx, made.TokenKey)
	if err != nil {
		i.tokens.unsure = made.ID

		return fmt.Errorf("change the token key: %w", err)
	}

	i.tokens.all, i.tokens.private = slices.Insert(i.tokens.all, 0, made), private
	i.cleanUpKeys(ctx) // The old private key is one of them now.

	return nil
}

// newTokenKey makes a key and puts its private half into the store.
func (i *Issuer) newTokenKey(
	ctx context.Context, now time.Time,
) (tokenKey, secrets.Bytes, error) {
	var (
		none  tokenKey
		empty secrets.Bytes
	)

	private, err := i.deps.PKI.NewKey()
	if err != nil {
		return none, empty, fmt.Errorf("make a key: %w", err)
	}

	signer, err := i.deps.PKI.Signer(private)
	if err != nil {
		return none, empty, fmt.Errorf("make a key: %w", err)
	}

	public, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		return none, empty, fmt.Errorf("make a key: %w", err)
	}

	row := identity.TokenKey{
		ID: typeid.Suffix(now, idbytes.New()), PublicKey: public, MadeAt: now,
	}

	err = i.deps.Keys.WriteServerKey(ctx, tokenKeyPrefix+row.ID, private)
	if err != nil {
		return none, empty, keyError(err)
	}

	return tokenKey{row, signer.Public()}, private, nil
}

// cleanUpKeys deletes the private keys that no longer sign. What it can't delete now
// waits for the next change or start.
func (i *Issuer) cleanUpKeys(ctx context.Context) {
	err := i.deleteLeftKeys(ctx)
	if err != nil {
		i.deps.Log.WarnContext(ctx, "can't delete old token keys", "error", err)
	}
}

// deleteLeftKeys deletes each private key of a token key but the newest one's: the old one
// after a change, and what a change that stopped has left.
func (i *Issuer) deleteLeftKeys(ctx context.Context) error {
	names, err := i.deps.Keys.ListServerKeys(ctx)
	if err != nil {
		return fmt.Errorf("list the server's keys: %w", err)
	}

	current := ""
	if len(i.tokens.all) > 0 {
		current = tokenKeyPrefix + i.tokens.all[0].ID
	}

	var failures []error

	for _, name := range names {
		if strings.HasPrefix(name, tokenKeyPrefix) && name != current {
			failures = append(failures, i.deps.Keys.DeleteServerKey(ctx, name))
		}
	}

	return errors.Join(failures...)
}

// deleteEndedRows drops each public key whose tokens count no longer:
// [identity.TokenKeyGrace] after the next one replaced it, and no later than
// [identity.TokenKeyGrace] after it could last sign. A row that can't go now goes at
// the next start.
func (i *Issuer) deleteEndedRows(ctx context.Context, now time.Time) {
	// The oldest ends first, so only the end of the list can have ended.
	for last := len(i.tokens.all) - 1; last > 0; last-- {
		ended := i.tokens.all[last]

		until := i.tokens.all[last-1].MadeAt
		if latest := ended.MadeAt.Add(longestSigning); latest.Before(until) {
			until = latest
		}

		if now.Before(until.Add(identity.TokenKeyGrace)) {
			return
		}

		err := i.deps.Records.DeleteTokenKey(ctx, ended.ID)
		if err != nil {
			i.deps.Log.WarnContext(ctx, "can't delete an old token key's row", "key_id", ended.ID,
				"error", err)
		}

		i.tokens.all = i.tokens.all[:last]
	}
}

// fits says whether the signer has the private half of the public key.
func fits(signer crypto.Signer, public crypto.PublicKey) bool {
	own, ok := public.(interface {
		Equal(other crypto.PublicKey) bool
	})

	return ok && own.Equal(signer.Public())
}
