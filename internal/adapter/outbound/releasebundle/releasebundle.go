// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releasebundle verifies the archive of a release's bundle.
package releasebundle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"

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

var errRelease = errors.New("archive does not fit the release")

var fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Verify reads archive and checks that it is platform's in release: its size and
// digest, and signature, which is the content of its .sigstore.json file and has
// to be the release workflow's on main, at release.Commit. It ignores release.Identity. It
// keeps Sigstore's trusted root in trustDir. It reads at most one byte more than
// the listed size.
func Verify(
	ctx context.Context, release releaselist.Release, platform string,
	archive io.Reader, signature []byte, trustDir string,
) error {
	//nolint:exhaustruct_v5 // The zero value checks everything.
	return verifier{}.verify(ctx, release, platform, archive, signature, trustDir)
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
	archive io.Reader, signature []byte, trustDir string,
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

	if listed.Size <= 0 || listed.Size == math.MaxInt64 {
		return errRelease
	}

	hash := sha256.New()

	size, err := io.Copy(hash, io.LimitReader(archive, listed.Size+1))
	if err != nil {
		return fmt.Errorf("read archive: %w", err)
	}

	sum := hash.Sum(nil)
	if size != listed.Size || "sha256:"+hex.EncodeToString(sum) != listed.Digest {
		return fmt.Errorf("%w: another size or digest", errRelease)
	}

	return v.verifySignature(trusted, release.Commit, sum, signature)
}

// verifySignature needs only an already checked archive digest.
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
