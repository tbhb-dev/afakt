// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package github

import (
	"fmt"
	"net"
	"net/netip"
	"strconv"

	"go.tbhb.dev/afakt/internal/platform/config"
)

const defaultWebhookPort = 8085 // The present server has 8084.

// Config is what the module reads at start.
type Config struct {
	WebhookAddress string `toml:"webhook_address"` // Without it, no webhook arrives.
	WebhookPort    uint16 `toml:"webhook_port"`
	// WebhookSecretFile has the key that signs the webhooks. A program takes it from
	// AFAKT_NEXT_WEBHOOKS_GITHUB_SECRET_FILE, and no file of configuration has it.
	WebhookSecretFile string `toml:"-"`
}

// DefaultConfig listens on nothing and has no secret.
func DefaultConfig() Config {
	return Config{WebhookAddress: "", WebhookPort: defaultWebhookPort, WebhookSecretFile: ""}
}

// Validate refuses an address that isn't an IP address. Which ones the program permits, the
// module learns when the program builds it.
func (c Config) Validate() error {
	if c.WebhookAddress == "" {
		return nil
	}

	_, err := netip.ParseAddr(c.WebhookAddress)
	if err != nil {
		return fmt.Errorf("%w: github.webhook_address %q", config.ErrBind, c.WebhookAddress)
	}

	return nil
}

// WebhookListen returns where the webhook route listens, or "" without webhook_address.
func (c Config) WebhookListen() string {
	if c.WebhookAddress == "" {
		return ""
	}

	return net.JoinHostPort(c.WebhookAddress, strconv.Itoa(int(c.WebhookPort)))
}
