// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releasebundle verifies the signature of a release's bundle.
package releasebundle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
)

// The one signer of bundles. The release list names a signer too, but whoever
// holds the key of the list could name their own there.
const (
	issuer   = "https://token.actions.githubusercontent.com"
	identity = "https://github.com/tbhb-dev/afakt/.github/workflows/release.yml@refs/heads/main"
)

var errRelease = errors.New("release can't be verified")

var fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Verify checks that signature, the content of a .sigstore.json file, is the
// release workflow's on main, at release.Commit, for the digest that release
// lists for platform. It doesn't see the archive, so whoever downloads that
// checks its bytes against the same digest. It ignores release.Identity, and
// keeps Sigstore's trusted root in trustDir.
func Verify(
	ctx context.Context, release releaselist.Release, platform string,
	signature []byte, trustDir string,
) error {
	//nolint:exhaustruct_v5 // The zero value checks everything.
	return verifier{}.verify(ctx, release, platform, signature, trustDir)
}

// verifier holds what tests replace. Without trusted, it takes Sigstore's.
type verifier struct {
	trusted root.TrustedMaterial
	// A virtual Sigstore issues no SCT. Nothing else sets this.
	noSCT bool
}

func (v verifier) checks() []verify.VerifierOption {
	opts := []verify.VerifierOption{verify.WithTransparencyLog(1), verify.WithObserverTimestamps(1)}
	if !v.noSCT {
		opts = append(opts, verify.WithSignedCertificateTimestamps(1))
	}

	return opts
}

func (v verifier) verify(
	ctx context.Context, release releaselist.Release, platform string,
	signature []byte, trustDir string,
) error {
	listed, found := release.Platforms[platform]
	if !found {
		return fmt.Errorf("%w: no %s", errRelease, platform)
	}

	// First, so that a host without a trusted root does no other work.
	trusted := v.trusted
	if trusted == nil {
		loaded, err := trustedRoot(ctx, trustDir, tuf.DefaultMirror, tuf.DefaultRoot())
		if err != nil {
			return fmt.Errorf("get Sigstore's trusted root: %w", err)
		}

		trusted = loaded
	}

	digest, prefixed := strings.CutPrefix(listed.Digest, "sha256:")

	sum, err := hex.DecodeString(digest)
	if err != nil || !prefixed || len(sum) != sha256.Size {
		return fmt.Errorf("%w: no SHA-256 digest for %s", errRelease, platform)
	}

	return v.verifySignature(trusted, release.Commit, sum, signature)
}

// verifySignature needs only the archive's digest.
func (v verifier) verifySignature(
	trusted root.TrustedMaterial,
	commit string,
	sum, signature []byte,
) error {
	if !fullCommit.MatchString(commit) {
		return fmt.Errorf("%w: expected a full release commit", errRelease)
	}

	var signed bundle.Bundle

	parseErr := signed.UnmarshalJSON(signature)
	checker, checkerErr := verify.NewVerifier(trusted, v.checks()...)
	signer, signerErr := verify.NewShortCertificateIdentity(issuer, "", identity, "")

	signer.SourceRepositoryDigest = commit

	err := errors.Join(parseErr, checkerErr, signerErr)
	if err == nil {
		_, err = checker.Verify(&signed, verify.NewPolicy(
			verify.WithArtifactDigest("sha256", sum), verify.WithCertificateIdentity(signer),
		))
	}

	if err != nil {
		return fmt.Errorf("verify signature: %w", err)
	}

	return nil
}
