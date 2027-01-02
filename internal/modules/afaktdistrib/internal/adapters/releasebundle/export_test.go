// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle

import (
	"context"

	"github.com/sigstore/sigstore-go/pkg/root"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

var TrustedRoot = trustedRoot //nolint:gochecknoglobals // It exports it to the tests.

// VerifyWith is Verify with another trusted root. A virtual Sigstore issues no
// SCT, so unless strict it does not ask for one.
func VerifyWith(
	trusted root.TrustedMaterial, strict bool, listed release.Release, signature []byte,
) error {
	local := Verifier{trustDir: "", trusted: trusted, noSCT: !strict}

	return local.Verify(context.Background(), listed, "linux_amd64", signature)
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
	local := Verifier{trustDir: "", trusted: trusted, noSCT: false}

	return local.verifyImage(context.Background(), digest, bundles,
		signer{issuer: issuer, identity: identity, commit: "", statement: statement})
}

// VerifyDigestWith exercises strict signature checking with saved trust material.
func VerifyDigestWith(trusted root.TrustedMaterial, commit string, sum, signature []byte) error {
	local := Verifier{trustDir: "", trusted: trusted, noSCT: false}

	return local.verifySignature(trusted, commit, sum, signature)
}
