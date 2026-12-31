// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
)

func TestConfig(t *testing.T) {
	t.Parallel()

	config := identity.DefaultConfig()
	if config.TrustDomain != "" {
		t.Errorf("default %q", config.TrustDomain)
	}

	for _, name := range []string{
		"", "prod.example.com", "a", "my_cell-1.afakt.internal", strings.Repeat("a", 255),
	} {
		config.TrustDomain = name

		err := config.Validate()
		if err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}

	for _, name := range []string{
		"Prod.example.com", "spiffe://prod.example.com", "prod.example.com/server",
		"prod.example.com:8443", "a b", "a..b", ".a", "a.", strings.Repeat("a", 256),
	} {
		config.TrustDomain = name

		err := config.Validate()
		if !errors.Is(err, identity.ErrInvalid) {
			t.Errorf("%q passes: %v", name, err)
		}
	}
}

func TestTrustDomainError(t *testing.T) {
	t.Parallel()

	var err error = identity.TrustDomainError{Configured: "new.example", Kept: "old.example"}

	text := fmt.Sprint(err)
	if !errors.Is(err, identity.ErrTrustDomain) || !strings.Contains(text, "new.example") ||
		!strings.Contains(text, "old.example") {
		t.Error(text)
	}
}
