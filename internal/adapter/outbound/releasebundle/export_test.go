// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle

import (
	"context"

	"github.com/sigstore/sigstore-go/pkg/root"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
)

var TrustedRoot = trustedRoot //nolint:gochecknoglobals // It exports it to the tests.

// VerifyWith is Verify with another trusted root. A virtual Sigstore issues no
// SCT, so unless strict it does not ask for one.
func VerifyWith(
	trusted root.TrustedMaterial, strict bool, release releaselist.Release, signature []byte,
) error {
	local := verifier{trusted: trusted, noSCT: !strict}

	return local.verify(context.Background(), release, "linux_amd64", signature, "")
}

// ImageSigner returns the issuer, the identity and the statement that VerifyImage
// expects.
func ImageSigner() (string, string, string) {
	return imageSigner().issuer, imageSigner().identity, imageSigner().statement
}

// VerifyImageWith is VerifyImage with another trusted root, signer and statement. It
// turns no check off.
func VerifyImageWith(
	trusted root.TrustedMaterial, issuer, identity, statement, digest string, bundles ...[]byte,
) error {
	return (verifier{trusted: trusted, noSCT: false}).verifyImage(context.Background(), digest,
		bundles, "", signer{issuer: issuer, identity: identity, commit: "", statement: statement})
}

// VerifyDigestWith exercises strict signature checking with saved trust material.
func VerifyDigestWith(trusted root.TrustedMaterial, commit string, sum, signature []byte) error {
	return (verifier{trusted: trusted, noSCT: false}).verifySignature(
		trusted,
		commit,
		sum,
		signature,
	)
}
