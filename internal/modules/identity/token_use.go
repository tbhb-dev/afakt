// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import (
	"bytes"
	"time"
)

// OneTimeToken is what the server recorded of a token that works once.
type OneTimeToken struct {
	ExpiresAt time.Time
	UsedAt    time.Time
	// UsedBy is the caller bytes (such as a public key) that used the token,
	// when UsedAt isn't zero.
	UsedBy []byte
}

// TokenUse is what [JudgeTokenUse] decides for one attempt to use a one-time token.
type TokenUse int

// The outcomes of [JudgeTokenUse].
const (
	// TokenFresh means the token has not been used and has not ended.
	TokenFresh TokenUse = iota + 1
	// TokenRepeat means the same caller used the token before and it has not ended.
	TokenRepeat
	// TokenUsedByOther means another caller used the token, whether or not it has ended.
	TokenUsedByOther
	// TokenEnded means the token has ended, unused or used by the same caller.
	TokenEnded
)

// JudgeTokenUse says what an attempt with caller gets from a one-time token at now.
// Another caller's use comes before expiry so the caller learns that somebody else was first.
func JudgeTokenUse(token OneTimeToken, caller []byte, now time.Time) TokenUse {
	used := !token.UsedAt.IsZero()

	switch {
	case used && !bytes.Equal(token.UsedBy, caller):
		return TokenUsedByOther
	case !now.Before(token.ExpiresAt):
		return TokenEnded
	case used:
		return TokenRepeat
	default:
		return TokenFresh
	}
}
