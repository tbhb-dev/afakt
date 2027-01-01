// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af

import (
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

func TestSignInFailureKeepsCredentialsPrivate(t *testing.T) {
	t.Parallel()

	const sensitive = "TEST-CERTIFICATE-OR-KEY-BYTES"

	for code, cause := range map[string]error{
		"broken-sign-in":  identity.ErrBrokenSignIn,
		"in-workload":     identity.ErrInWorkload,
		"key-unreadable":  identity.ErrKeyUnreadable,
		"keychain-denied": identity.ErrKeychainDenied,
		"keychain-locked": identity.ErrKeychainLocked,
		"no-key-store":    identity.ErrNoLocalKeyStore,
	} {
		var stderr strings.Builder

		err := signInFailure(fmt.Errorf("%w: %s", cause, sensitive))
		status := cli.Exit(err, &stderr, cli.OutputMode{Format: cli.ModeJSON, Agent: false})

		if status != 1 || !strings.Contains(stderr.String(), `"code":"`+code+`"`) ||
			strings.Contains(
				err.Error(),
				sensitive,
			) || strings.Contains(stderr.String(), sensitive) {
			t.Errorf("sign-in failure for %s did not produce a safe status 1 diagnostic", code)
		}
	}
}
