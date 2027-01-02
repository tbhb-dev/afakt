// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle_test

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/testing/ca"
	"github.com/sigstore/sigstore-go/pkg/tlog"
	"google.golang.org/protobuf/encoding/protojson"

	protobundle "github.com/sigstore/protobuf-specs/gen/pb-go/bundle/v1"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	protorekor "github.com/sigstore/protobuf-specs/gen/pb-go/rekor/v1"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasebundle"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

const (
	workflow = "https://github.com/tbhb-dev/afakt/.github/workflows/release.yml@refs/heads/main"
	actions  = "https://token.actions.githubusercontent.com"
	archive  = "the archive"
)

// wantMismatch is sigstore-go's text for a certificate with another signer. Its
// order of checks decides that the SAN and issuer come before the commit, which
// the certificates of the virtual Sigstore don't have.
func wantMismatch(field, expected, actual string) string {
	return "expected " + field + ` value "` + expected + `", got "` + actual + `"`
}

// wantCommit is sigstore-go's text for a certificate with another commit, or with
// none, as in every certificate of the virtual Sigstore. That check is its last,
// so a test signature that gets there has passed all the others.
func wantCommit(expected, actual string) string {
	return `expected SourceRepositoryDigest to be "` + expected + `", got "` + actual + `"`
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// must keeps nilaway and the reader out of errors that fail the test anyway.
//
//nolint:ireturn // It returns what the caller passed in.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}

	return value
}

// signing is what one .sigstore.json differs in from a good one.
type signing struct {
	identity, issuer, content string
	unlogged, altered         bool
}

// sign returns a .sigstore.json as a virtual Sigstore makes it. Without any
// field set, it is the release workflow's signature of the archive.
func sign(t *testing.T, sigstore *ca.VirtualSigstore, how signing) []byte {
	t.Helper()

	content := []byte(cmp.Or(how.content, archive))
	entity := must(
		sigstore.Sign(cmp.Or(how.identity, workflow), cmp.Or(how.issuer, actions), content),
	)

	sum := sha256.Sum256(content)
	signed := must(entity.SignatureContent()).Signature()

	if how.altered {
		signed[len(signed)-1] ^= 1
	}

	chain := []*protocommon.X509Certificate{
		{RawBytes: must(entity.VerificationContent()).Certificate().Raw},
	}
	material := &protobundle.VerificationMaterial{
		Content: &protobundle.VerificationMaterial_X509CertificateChain{
			X509CertificateChain: &protocommon.X509CertificateChain{Certificates: chain},
		},
		TimestampVerificationData: &protobundle.TimestampVerificationData{
			Rfc3161Timestamps: []*protocommon.RFC3161SignedTimestamp{
				{SignedTimestamp: must(entity.Timestamps())[0]},
			},
		},
		TlogEntries: nil,
	}

	if !how.unlogged {
		// The virtual Sigstore leaves out two fields that a real bundle has.
		entry := must(entity.TlogEntries())[0].TransparencyLogEntry()
		entry.KindVersion = &protorekor.KindVersion{Kind: "hashedrekord", Version: "0.0.1"}
		entry.InclusionPromise = &protorekor.InclusionPromise{
			SignedEntryTimestamp: must(sigstore.RekorSignPayload(tlog.RekorPayload{
				Body:           base64.StdEncoding.EncodeToString(entry.GetCanonicalizedBody()),
				IntegratedTime: entry.GetIntegratedTime(), LogIndex: entry.GetLogIndex(),
				LogID: hex.EncodeToString(entry.GetLogId().GetKeyId()),
			})),
		}
		material.TlogEntries = []*protorekor.TransparencyLogEntry{entry}
	}

	digest := &protocommon.HashOutput{Algorithm: protocommon.HashAlgorithm_SHA2_256, Digest: sum[:]}
	message := &protocommon.MessageSignature{MessageDigest: digest, Signature: signed}

	return must(protojson.Marshal(&protobundle.Bundle{
		MediaType:            "application/vnd.dev.sigstore.bundle+json;version=0.1",
		VerificationMaterial: material,
		Content:              &protobundle.Bundle_MessageSignature{MessageSignature: message},
	}))
}

// verifyCase is what one release and signature differ in from good ones.
type verifyCase struct {
	want      string
	strict    bool
	signing   signing
	signature []byte
	release   func(*release.Release)
}

func run(t *testing.T, sigstore *ca.VirtualSigstore, test verifyCase) {
	t.Helper()

	signature := sign(t, sigstore, test.signing)
	if test.signature != nil {
		signature = test.signature
	}

	signed := listed()
	if test.release != nil {
		test.release(&signed)
	}

	err := releasebundle.VerifyWith(sigstore, test.strict, signed, signature)
	if (err == nil) != (test.want == "") ||
		(err != nil && !strings.Contains(err.Error(), test.want)) {
		t.Fatalf("got %v, want %q", err, test.want)
	}
}

func TestVerify(t *testing.T) {
	t.Parallel()

	sigstore := must(ca.NewVirtualSigstore())
	otherWorkflow := strings.Replace(workflow, "release.yml", "ci.yml", 1)
	otherBranch := strings.Replace(workflow, "main", "topic", 1)
	otherIssuer := "https://issuer.example"
	other := strings.Replace(workflow, "tbhb-dev", "someone", 1)
	commit := strings.Repeat("a", 40)

	//nolint:exhaustruct_v5 // A case names only what it changes.
	for title, test := range map[string]verifyCase{
		"no source commit": {want: wantCommit(commit, "")},
		"no platform": {want: "no linux_amd64", release: func(r *release.Release) {
			delete(r.Platforms, "linux_amd64")
		}},
		"empty digest": {want: "no SHA-256 digest", release: func(r *release.Release) {
			r.Platforms["linux_amd64"] = release.Platform{Address: "", Digest: "", Size: 1}
		}},
		"digest without sha256:": {want: "no SHA-256 digest", release: func(r *release.Release) {
			platform := r.Platforms["linux_amd64"]
			platform.Digest = strings.TrimPrefix(platform.Digest, "sha256:")
			r.Platforms["linux_amd64"] = platform
		}},
		"no signature":      {signature: []byte{}, want: "verify signature"},
		"altered signature": {signing: signing{altered: true}, want: "failed to verify"},
		"of another file":   {signing: signing{content: "another"}, want: "failed to verify"},
		"not logged":        {signing: signing{unlogged: true}, want: "log entries"},
		"no SCT":            {strict: true, want: "certificate timestamp"},
		"other workflow": {
			signing: signing{identity: otherWorkflow},
			want:    wantMismatch("SAN", workflow, otherWorkflow),
		},
		"other branch": {
			signing: signing{identity: otherBranch},
			want:    wantMismatch("SAN", workflow, otherBranch),
		},
		"other issuer": {
			signing: signing{issuer: otherIssuer},
			want:    wantMismatch("issuer", actions, otherIssuer),
		},
		"issuer that clears the screen": {
			signing: signing{issuer: otherIssuer + "\x1b[2J\u202e"},
			want:    wantMismatch("issuer", actions, otherIssuer+`\x1b[2J\u202e`),
		},
		"signer that the list names": {
			signing: signing{identity: other},
			want:    wantMismatch("SAN", workflow, other),
			release: func(r *release.Release) { r.Identity = other },
		},
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			run(t, sigstore, test)
		})
	}
}

// The canceled context keeps it off the network.
func TestVerifyWithoutTrustedRoot(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := releasebundle.New(t.TempDir()).Verify(ctx, listed(), "linux_amd64", nil)
	if err == nil || !strings.Contains(err.Error(), "get Sigstore's trusted root") {
		t.Fatalf("got %v, want no trusted root", err)
	}

	// Nobody looked at the signature, so nobody may call it bad.
	digest := listed().Platforms["linux_amd64"].Digest

	err = releasebundle.VerifyImage(ctx, digest, [][]byte{nil}, t.TempDir())
	if !errors.Is(err, afaktdistrib.ErrTrustedRoot) || errors.Is(err, afaktdistrib.ErrSignature) {
		t.Fatalf("image: got %v, want no trusted root", err)
	}
}

func listed() release.Release {
	sum := sha256.Sum256([]byte(archive))

	return release.Release{
		Version: "v1", Commit: strings.Repeat("a", 40), Sequence: 1, Identity: workflow,
		Platforms: map[string]release.Platform{"linux_amd64": {
			Address: "r/bundle@sha256:0", Digest: "sha256:" + hex.EncodeToString(sum[:]),
			Size: int64(len(archive)),
		}},
	}
}

// The fixture is the linux_amd64 signature from v0.1.0-dev.2424_b3c8eaf.
// The saved trusted root and authenticated observer time let Sigstore verify
// the historical certificate and log keys after their validity periods end.
func TestReleasedSignature(t *testing.T) {
	t.Parallel()

	fixture := strings.Fields(string(must(os.ReadFile("testdata/released.txt"))))
	commit := fixture[len(fixture)-2]
	sum := must(hex.DecodeString(fixture[len(fixture)-1]))
	signature := must(os.ReadFile("testdata/released.sigstore.json"))
	trusted := must(root.NewTrustedRootFromPath("testdata/trusted_root.json"))

	for revision, want := range map[string]string{
		commit:                  "",
		strings.Repeat("a", 40): wantCommit(strings.Repeat("a", 40), commit),
		"":                      "expected a full release commit",
		commit[:7]:              "expected a full release commit",
	} {
		err := releasebundle.VerifyDigestWith(trusted, revision, sum, signature)
		if (err == nil) != (want == "") || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("commit %q: got %v, want %q", revision, err, want)
		}
	}
}

// The fixture is what cosign published beside the public base-alpine image. The
// text file has the image's digest and the signer.
func TestImageSignature(t *testing.T) {
	t.Parallel()

	fixture := strings.Fields(string(must(os.ReadFile("testdata/image.txt"))))
	digest, signer := fixture[len(fixture)-2], fixture[len(fixture)-1]
	good := must(os.ReadFile("testdata/image.sigstore.json"))
	trusted := must(root.NewTrustedRootFromPath("testdata/trusted_root.json"))
	issuer, private, statement := releasebundle.ImageSigner()
	otherWorkflow := strings.Replace(signer, "base-images", "ci", 1)
	otherBranch := strings.Replace(signer, "main", "topic", 1)

	// Written out, so that a typing error in the constants shows.
	if issuer != "https://token.actions.githubusercontent.com" ||
		private != "https://github.com/tbhb-dev/tbhbdev-private/.github/workflows/"+
			"afakt-workload-agents.yml@refs/heads/main" ||
		statement != "https://sigstore.dev/cosign/sign/v1" {
		t.Errorf("the publisher is %s from %s, with %s", private, issuer, statement)
	}

	//nolint:exhaustruct_v5 // A case names only what it changes.
	for title, test := range map[string]struct {
		issuer, signer, statement, digest string
		bundles                           [][]byte
		good                              bool
	}{
		"good":                   {bundles: [][]byte{good}, good: true},
		"good after a broken":    {bundles: [][]byte{[]byte("{"), good}, good: true},
		"no bundle":              {},
		"broken JSON":            {bundles: [][]byte{good[1:]}},
		"other issuer":           {issuer: "https://issuer.example", bundles: [][]byte{good}},
		"other workflow":         {signer: otherWorkflow, bundles: [][]byte{good}},
		"other branch":           {signer: otherBranch, bundles: [][]byte{good}},
		"private image's signer": {signer: private, bundles: [][]byte{good}},
		"list of software":       {statement: "https://spdx.dev/Document", bundles: [][]byte{good}},
		"other digest":           {digest: "sha256:" + strings.Repeat("a", 64), bundles: [][]byte{good}},
		"no digest":              {digest: "latest", bundles: [][]byte{good}},
	} {
		err := releasebundle.VerifyImageWith(trusted, cmp.Or(test.issuer, issuer),
			cmp.Or(test.signer, signer), cmp.Or(test.statement, statement),
			cmp.Or(test.digest, digest), test.bundles...)
		if (err == nil) != test.good || errors.Is(err, afaktdistrib.ErrSignature) == test.good {
			t.Errorf("%s: %v", title, err)
		}
	}
}
