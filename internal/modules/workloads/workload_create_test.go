// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Safety: no placeholder takes a variable that afakt sets itself, or that another one has.
func TestPlaceholderCheck(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"HOME", "HOSTNAME", "CURL_CA_BUNDLE", "SSL_CERT_FILE", "GIT_SSL_CAINFO",
		"ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN", "NODE_EXTRA_CA_CERTS",
		"CODEX_CA_CERTIFICATE", "CLOUD_CODE_URL", "USER_INFO_OVERRIDE_URL", "AGY_CA_CERT",
		"", "A=B", "1A", strings.Repeat("A", 65),
	} {
		if workloads.ValidPlaceholderEnvName(name) {
			t.Errorf("a placeholder can take %q", name)
		}
	}

	const token = "GH_TOKEN"

	for name, test := range map[string]struct {
		envNames []string
		generate bool
		field    string
	}{
		"one name":       {[]string{token}, true, ""},
		"not generated":  {[]string{token}, false, "p.generate"},
		"no name":        {nil, true, "p.envNames"},
		"too many names": {[]string{"A", "B", "C", "D", "E"}, true, "p.envNames"},
		"afakt's name":   {[]string{token, "HOME"}, true, "p.envNames[1]"},
		"taken name":     {[]string{"TAKEN"}, true, "p.envNames[0]"},
		"twice the same": {[]string{token, token}, true, "p.envNames[1]"},
	} {
		placeholder := workloads.CredentialPlaceholder{
			EnvNames: test.envNames, Generate: test.generate,
		}
		err := placeholder.Check("p", map[string]bool{"TAKEN": true})

		refused, isField := errors.AsType[*workloads.CredentialFieldError](err)

		switch {
		case test.field == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case test.field != "" && (!isField || refused.Field != test.field ||
			!errors.Is(err, workloads.ErrInvalidWorkload)):
			t.Errorf("%s: got %v, want a refusal of %s", name, err, test.field)
		}
	}
}
