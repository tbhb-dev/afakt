// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverfailure_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/common"
)

var errNoAnswer = errors.New("connection reset")

func TestSilenceSendsAgainOnlyWithoutAnAnswer(t *testing.T) {
	t.Parallel()

	refused := &sdk.Error{
		Status: http.StatusNotFound,
		//exhaustruct:ignore
		Problem: common.Error{}, Body: nil, Header: nil,
	}

	for name, test := range map[string]struct {
		limit time.Duration
		over  bool // The request's context has ended.
		err   error
		want  bool
	}{
		"no answer":           {time.Second, false, errNoAnswer, true},
		"the server refused":  {time.Second, false, refused, false},
		"an answer too large": {time.Second, false, sdk.ErrAnswerTooLarge, false},
		"no patience":         {0, false, errNoAnswer, false},
		"the request ended":   {time.Second, true, errNoAnswer, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if test.over {
				cancel()
			}

			silence := serverfailure.Silence{Limit: test.limit}
			if got := silence.Again(ctx, time.Now(), test.err); got != test.want {
				t.Errorf("Again = %t", got)
			}
		})
	}
}

// A try that the computer slept through counts for 10 s, so the sleep doesn't use
// up the patience, and the tries still end.
func TestSilenceCountsALongTryInPart(t *testing.T) {
	t.Parallel()

	silence := serverfailure.Silence{Limit: 15 * time.Second}
	asleep := time.Now().Add(-10 * time.Minute)

	first := silence.Again(t.Context(), asleep, errNoAnswer)
	second := silence.Again(t.Context(), asleep, errNoAnswer)
	third := silence.Again(t.Context(), asleep, errNoAnswer)

	if !first || !second || third {
		t.Errorf("Again = %t, %t, %t", first, second, third)
	}
}
