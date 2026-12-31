// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import (
	"fmt"
	"slices"
	"strings"
)

// Config is what the module reads when the server starts.
type Config struct {
	// TrustDomain is the name in each identity, such as prod.example.com. Empty means
	// one that the server makes from the deployment's ID. A deployment never changes it.
	TrustDomain string `toml:"trust_domain"`
}

const maxTrustDomain = 255 // SPIFFE's limit, in bytes.

// DefaultConfig returns the configuration of a module that nothing configures.
func DefaultConfig() Config { return Config{TrustDomain: ""} }

// Validate refuses a name that can't be a trust domain: SPIFFE allows lowercase letters,
// digits, dots, dashes and underscores. A certificate also needs a part before and after
// each dot.
func (c *Config) Validate() error {
	name := c.TrustDomain
	if name == "" {
		return nil
	}

	other := func(char rune) bool {
		return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789.-_", char)
	}
	if len(name) > maxTrustDomain || strings.ContainsFunc(name, other) ||
		slices.Contains(strings.Split(name, "."), "") {
		return fmt.Errorf("%w: identity.trust_domain %q must be a name such as prod.example.com,"+
			" in lowercase and without a scheme or a path", ErrInvalid, name)
	}

	return nil
}
