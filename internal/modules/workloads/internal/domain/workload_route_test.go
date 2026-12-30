// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

// Only the exact names on port 443 lead to the model proxy. No spelling of a token
// host leads outside, unless the proxy doesn't answer for it.
func TestTokenCasePortDot(t *testing.T) {
	t.Parallel()

	const model, token = egress.ModelName, egress.AgyOAuthHost

	for _, test := range []struct {
		name       string
		port       uint16
		agy, other domain.Route // with agy's token host, and without one
	}{
		{model, 443, domain.Model, domain.Model},
		{model, 80, domain.Outside, domain.Outside},
		{"LLM.afakt.internal", 443, domain.Outside, domain.Outside},
		{model + ".", 443, domain.Outside, domain.Outside},
		{"api.afakt.internal", 443, domain.Outside, domain.Outside},
		{token, 443, domain.Model, domain.Outside},
		{token, 80, domain.Nowhere, domain.Outside},
		{token + ".", 443, domain.Nowhere, domain.Outside},
		{"OAuth2.googleapis.com", 443, domain.Nowhere, domain.Outside},
		{"OAUTH2.GOOGLEAPIS.COM.", 80, domain.Nowhere, domain.Outside},
		{token + "..", 443, domain.Outside, domain.Outside},
		{"example.com", 443, domain.Outside, domain.Outside},
	} {
		agy := domain.RouteTo(test.name, test.port, token)
		other := domain.RouteTo(test.name, test.port)

		if agy != test.agy || other != test.other {
			t.Errorf("%s:%d: got %d with agy and %d without, want %d and %d",
				test.name, test.port, agy, other, test.agy, test.other)
		}
	}
}
