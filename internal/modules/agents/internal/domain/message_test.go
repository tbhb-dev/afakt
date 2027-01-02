// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

// Safety: every allowed and refused message state change matches RFC 0031, any new state
// missing from the table fails the test, and unknown stored states return an error.
func TestMessageRules(t *testing.T) {
	t.Parallel()

	all := domain.MessageStates()
	none := allowRow(all)
	table := map[domain.MessageState]map[domain.MessageState]bool{
		domain.MessageQueued: allowRow(all, domain.MessageDelivering, domain.MessageRefused),
		domain.MessageDelivering: allowRow(
			all,
			domain.MessageDelivered,
			domain.MessageDeliveryUnknown,
		),
		domain.MessageDelivered: allowRow(
			all, domain.MessageAnswered, domain.MessageInterrupted, domain.MessageFailed,
		),
		domain.MessageAnswered:        none,
		domain.MessageInterrupted:     none,
		domain.MessageFailed:          none,
		domain.MessageDeliveryUnknown: none,
		domain.MessageRefused:         none,
	}

	checkTransitions(t, domain.MessageQueued, all, table,
		domain.ErrUnknownMessageState, domain.ErrMessageTransition)
	checkParse(t, all, []string{"", "Queued", "DeliveryUnknown", unknownValue},
		domain.ParseMessageState, domain.ErrUnknownMessageState)
}
