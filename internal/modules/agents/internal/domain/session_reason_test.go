// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

type reasonExpect struct {
	turnEnd                            domain.TurnState
	hasTurn, continues, isInterruption bool
}

func checkSessionReason(t *testing.T, reason domain.SessionReason, want reasonExpect) {
	t.Helper()

	turn, hasTurn := reason.TurnEndState()
	if turn != want.turnEnd || hasTurn != want.hasTurn ||
		reason.TaskContinues() != want.continues ||
		reason.CountsAsInterruption() != want.isInterruption {
		t.Errorf("%q: got (%q,%t,%t,%t), want %+v", reason, turn, hasTurn,
			reason.TaskContinues(), reason.CountsAsInterruption(), want)
	}
}

// Safety: every distinct session failure reason in RFC 0031 maps to its turn end state
// and task continuation policy, any new reason missing from the table fails the test,
// and unknown stored reasons return an error.
func TestSessionReasons(t *testing.T) {
	t.Parallel()

	interrupted := reasonExpect{domain.TurnInterrupted, true, true, true}
	provider := reasonExpect{domain.TurnInterrupted, true, true, false}
	failed := reasonExpect{domain.TurnFailed, true, false, false}
	table := map[domain.SessionReason]reasonExpect{
		domain.ReasonAdapterExited: interrupted, domain.ReasonRelayLost: interrupted,
		domain.ReasonSessionOwnerLost: interrupted, domain.ReasonCancelIgnored: interrupted,
		domain.ReasonProviderLimit: provider, domain.ReasonProviderUnavailable: provider,
		domain.ReasonAgentStalled:     {domain.TurnFailed, true, true, true},
		domain.ReasonProtocolOversize: failed, domain.ReasonProtocolError: failed,
		domain.ReasonAgentUnresponsive: failed, domain.ReasonHarnessFailed: failed,
		domain.ReasonTranscriptFull: failed, domain.ReasonTranscriptStoreFull: failed,
		domain.ReasonHarnessRefusedSetting: {"", false, false, false},
	}

	reasons := domain.SessionReasons()
	if len(table) != len(reasons) {
		t.Fatalf("table has %d reasons, want %d", len(table), len(reasons))
	}

	for _, reason := range reasons {
		want, ok := table[reason]
		if !ok {
			t.Fatalf("reason %q missing from table", reason)
		}

		checkSessionReason(t, reason, want)
	}

	checkSessionReason(t, domain.SessionReason(unknownValue), reasonExpect{"", false, false, false})
	checkParse(t, reasons, []string{"", "HarnessFailed", "relay-closed", unknownValue},
		domain.ParseSessionReason, domain.ErrUnknownSessionReason)
}
