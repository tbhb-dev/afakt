// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimagetest

import "testing"

const (
	// PrivateRepo is the repository of a PrivateSite.
	PrivateRepo = "tbhb-dev/afakt-workload-agents"
	// PrivateToken is the only token that a PrivateSite takes.
	PrivateToken = "hunter2"

	privateHost = "ghcr.io"
)

// PrivateSite stands for GitHub's registry, with afakt's private image for arch and nobody's
// signature. In the end, only the registry itself may have seen credentials.
func PrivateSite(tb testing.TB, arch string) *Private {
	tb.Helper()

	registry := New(tb)
	registry.Image(tb, PrivateRepo, arch)

	site := new(Private)
	site.Registry, site.Host, site.SignIn = registry, privateHost, "tbhb-agent:"+PrivateToken
	site.Realm = "https://" + privateHost + "/token"

	tb.Cleanup(func() {
		for host, signedIn := range site.Asked() {
			if signedIn != (host == privateHost) {
				tb.Errorf("%s got credentials: %t", host, signedIn)
			}
		}
	})

	return site
}
