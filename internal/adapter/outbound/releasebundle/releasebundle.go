// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releasebundle verifies the signatures of a release's bundle and of
// afakt's private image.
package releasebundle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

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

// imageIdentity is the one signer of afakt's private image, from the same issuer.
const imageIdentity = "https://github.com/tbhb-dev/tbhbdev-private/" +
	".github/workflows/afakt-workload-agents.yml@refs/heads/main"

// imageStatement is the one kind of signed statement that vouches for an image.
// Others about the same digest, such as a list of its software, don't.
const imageStatement = "https://sigstore.dev/cosign/sign/v1"

var (
	// ErrSignature means that no signature of an image is the publishing workflow's.
	ErrSignature = errors.New("the image has no valid signature of its publisher")
	// ErrTrustedRoot means that nothing could be checked, so it says nothing
	// about a signature.
	ErrTrustedRoot = errors.New("get Sigstore's trusted root")

	errRelease = errors.New("release can't be verified")
	errVerify  = errors.New("verify signature")
)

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

// VerifyImage checks that one of bundles, each the content of a Sigstore bundle,
// is the publishing workflow's signature of digest, "sha256:" and 64 hexadecimal
// digits. The error is ErrSignature or ErrTrustedRoot, and never both. It keeps
// Sigstore's trusted root in trustDir.
func VerifyImage(ctx context.Context, digest string, bundles [][]byte, trustDir string) error {
	//nolint:exhaustruct_v5 // The zero value checks everything.
	return verifier{}.verifyImage(ctx, digest, bundles, trustDir, imageSigner())
}

// VerifyImageFromRoot checks bundles against the publishing workflow's signer
// using trusted instead of Sigstore's root, without SCT checks because a
// virtual Sigstore issues none. Only tests call it.
func VerifyImageFromRoot(
	ctx context.Context, trusted root.TrustedMaterial, digest string, bundles [][]byte,
) error {
	return verifier{trusted: trusted, noSCT: true}.verifyImage(
		ctx, digest, bundles, "", imageSigner(),
	)
}

// signer is who has to have made a signature, and the kind of statement in it. An
// image names no commit, and a release has no statement.
type signer struct{ issuer, identity, commit, statement string }

func imageSigner() signer {
	return signer{issuer: issuer, identity: imageIdentity, commit: "", statement: imageStatement}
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
	trusted, err := v.material(ctx, trustDir)
	if err != nil {
		return err
	}

	sum, valid := parseDigest(listed.Digest)
	if !valid {
		return fmt.Errorf("%w: no SHA-256 digest for %s", errRelease, platform)
	}

	return v.verifySignature(trusted, release.Commit, sum, signature)
}

func (v verifier) verifyImage(
	ctx context.Context, digest string, bundles [][]byte, trustDir string, expected signer,
) error {
	sum, valid := parseDigest(digest)
	if !valid || len(bundles) == 0 {
		return fmt.Errorf("%w: %d signatures of %q", ErrSignature, len(bundles), digest)
	}

	trusted, err := v.material(ctx, trustDir)
	if err != nil {
		return err
	}

	refused := []error{ErrSignature}

	for _, signature := range bundles {
		err = v.check(trusted, expected, sum, signature)
		if err == nil {
			return nil
		}

		refused = append(refused, err)
	}

	return errors.Join(refused...)
}

// material returns Sigstore's trusted root, or the one of a test.
//
//nolint:ireturn // sigstore-go takes this interface.
func (v verifier) material(ctx context.Context, trustDir string) (root.TrustedMaterial, error) {
	if v.trusted != nil {
		return v.trusted, nil
	}

	loaded, err := trustedRoot(ctx, trustDir, tuf.DefaultMirror, tuf.DefaultRoot())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTrustedRoot, err)
	}

	return loaded, nil
}

func parseDigest(digest string) ([]byte, bool) {
	digits, prefixed := strings.CutPrefix(digest, "sha256:")
	sum, err := hex.DecodeString(digits)

	return sum, err == nil && prefixed && len(sum) == sha256.Size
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

	release := signer{issuer: issuer, identity: identity, commit: commit, statement: ""}

	return v.check(trusted, release, sum, signature)
}

// check is the one check of a signature, for a release and for an image.
func (v verifier) check(
	trusted root.TrustedMaterial, expected signer, sum, signature []byte,
) error {
	var signed bundle.Bundle

	parseErr := signed.UnmarshalJSON(signature)
	checker, checkerErr := verify.NewVerifier(trusted, v.checks()...)
	certificate, signerErr := verify.NewShortCertificateIdentity(
		expected.issuer, "", expected.identity, "",
	)

	certificate.SourceRepositoryDigest = expected.commit

	var result *verify.VerificationResult

	err := errors.Join(parseErr, checkerErr, signerErr)
	if err == nil {
		result, err = checker.Verify(&signed, verify.NewPolicy(
			verify.WithArtifactDigest("sha256", sum), verify.WithCertificateIdentity(certificate),
		))
	}

	if err != nil {
		return fmt.Errorf("%w: %s", errVerify, visible(err.Error()))
	}

	kind := result.Statement.GetPredicateType()
	if kind != expected.statement {
		return fmt.Errorf("%w: expected statement %q, got %q", errVerify, expected.statement, kind)
	}

	return nil
}

// visible writes out what a terminal would obey or hide. The text can quote a
// certificate that anybody got from Sigstore.
func visible(text string) string {
	var out strings.Builder

	for _, char := range text {
		if unicode.IsGraphic(char) {
			out.WriteRune(char)
		} else {
			out.WriteString(strings.Trim(strconv.QuoteRuneToASCII(char), "'"))
		}
	}

	return out.String()
}
