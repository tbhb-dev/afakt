// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity_test

import (
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
)

func TestJudgeTokenUse(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	mine, other := []byte("mine"), []byte("other")

	for name, test := range map[string]struct {
		used   bool
		left   time.Duration
		caller []byte
		want   identity.TokenUse
	}{
		"unused":                    {false, time.Second, mine, identity.TokenFresh},
		"used with this key":        {true, time.Second, mine, identity.TokenRepeat},
		"used with another key":     {true, time.Second, other, identity.TokenUsedByOther},
		"used with another, ended":  {true, 0, other, identity.TokenUsedByOther},
		"used with another, past":   {true, -time.Second, other, identity.TokenUsedByOther},
		"used with this key, ended": {true, 0, mine, identity.TokenEnded},
		"unused, ended":             {false, 0, mine, identity.TokenEnded},
		"unused, past":              {false, -time.Second, mine, identity.TokenEnded},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			token := identity.OneTimeToken{
				ExpiresAt: now.Add(test.left),
				UsedAt:    time.Time{},
				UsedBy:    nil,
			}
			if test.used {
				token.UsedAt, token.UsedBy = now, mine
			}

			got := identity.JudgeTokenUse(token, test.caller, now)
			if got != test.want {
				t.Errorf("JudgeTokenUse() = %d, want %d", got, test.want)
			}
		})
	}
}
