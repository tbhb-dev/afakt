// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy_test

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

const githubHost = "api.github.com"

var errNoServer = errors.New("no server")

func deps(profile string, hosts map[string]http.Handler) afaktworkloadproxy.Deps {
	return afaktworkloadproxy.Deps{
		Log:        slog.New(slog.DiscardHandler),
		WorkloadID: "workload-1",
		Profile:    profile,
		Server:     func(context.Context) (net.Conn, error) { return nil, errNoServer },
		Hosts:      hosts,
	}
}

// The authority signs the model's name, the caller's extra hosts, and for agy, Google's
// token host.
func TestNames(t *testing.T) {
	t.Parallel()

	extra := map[string]http.Handler{githubHost: http.NotFoundHandler()}

	for profile, want := range map[string][]string{
		"claude-code:try": {egress.ModelName, githubHost},
		"agy:try":         {egress.ModelName, githubHost, egress.AgyOAuthHost},
	} {
		module, err := afaktworkloadproxy.New(deps(profile, extra))
		if err != nil || module == nil {
			t.Fatal(err)

			return // For the nil analyzer.
		}

		block, _ := pem.Decode(module.CertificatePEM())
		if block == nil {
			t.Fatal("no certificate")

			return
		}

		authority, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatal(err)

			return
		}

		if !slices.Equal(authority.PermittedDNSDomains, want) {
			t.Errorf("%s: the authority signs %v, want %v",
				profile, authority.PermittedDNSDomains, want)
		}
	}
}

func TestNewRefuses(t *testing.T) {
	t.Parallel()

	var none afaktworkloadproxy.Deps

	badHost := map[string]http.Handler{egress.ModelName: http.NotFoundHandler()}

	for name, incomplete := range map[string]afaktworkloadproxy.Deps{
		"nothing":       none,
		"no profile":    deps("", nil),
		"the model too": deps("claude-code:try", badHost),
	} {
		_, err := afaktworkloadproxy.New(incomplete)
		if err == nil {
			t.Errorf("%s: New took it", name)
		}
	}
}
