// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import (
	"encoding/json/jsontext"
	"errors"
)

// LocalSignIn is what af keeps of its sign-in on a computer beside its key, as RFC 0027
// has it. None of it is a secret.
type LocalSignIn struct {
	Address     string         `json:"address"` // https://HOST or https://HOST:PORT.
	TrustDomain string         `json:"trustDomain"`
	TrustBundle jsontext.Value `json:"trustBundle"` // In SPIFFE's JSON format.
	ClientID    string         `json:"clientId"`    // The ID in spiffe://DOMAIN/af/ID.
	Certificate string         `json:"certificate"` // One certificate in PEM.
	KeyInFile   bool           `json:"keyInFile"`
}

// Why af can't use or change its sign-in on a computer. The first six start with their
// code of RFC 0027.
var (
	ErrNotSignedIn     = errors.New("not-signed-in: this computer has no sign-in")
	ErrKeyUnreadable   = errors.New("key-unreadable: the key of af can't be used")
	ErrKeychainLocked  = errors.New("keychain-locked: the store with the key is locked")
	ErrKeychainDenied  = errors.New("keychain-denied: the system refuses access to the key")
	ErrNoLocalKeyStore = errors.New("no-key-store: this logon has no store for the key")
	ErrInWorkload      = errors.New("in-workload: a workload uses its own identity")

	ErrKeyInSystemStore = errors.New("the key is in the system's store: sign out first")
	ErrBrokenSignIn     = errors.New("the saved sign-in is broken: sign in again")
)
