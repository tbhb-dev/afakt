// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package github_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/github"
	"go.tbhb.dev/afakt/internal/platform/config"
)

// Only webhook_address turns the webhook's listener on.
func TestWebhookListen(t *testing.T) {
	t.Parallel()

	defaults := github.DefaultConfig()
	set := defaults
	set.WebhookAddress = "::1"
	other := set
	other.WebhookAddress, other.WebhookPort = "127.0.0.1", 9

	got := fmt.Sprintf("%q %q %q",
		defaults.WebhookListen(), set.WebhookListen(), other.WebhookListen())
	if got != `"" "[::1]:8085" "127.0.0.1:9"` {
		t.Error("webhooks arrive on", got)
	}

	for _, cfg := range []github.Config{defaults, set, other} {
		err := cfg.Validate()
		if err != nil {
			t.Error(cfg, err)
		}
	}
}

func TestAddressMustBeAnIPAddress(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"localhost", "127.0.0.1:80", "[::1]", " "} {
		cfg := github.DefaultConfig()
		cfg.WebhookAddress = address

		err := cfg.Validate()
		if !errors.Is(err, config.ErrBind) ||
			!strings.Contains(fmt.Sprint(err), "github.webhook_address") {
			t.Errorf("webhook_address %q: %v", address, err)
		}
	}
}
