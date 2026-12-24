// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle_test

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/testing/ca"
	"github.com/sigstore/sigstore-go/pkg/tlog"
	"google.golang.org/protobuf/encoding/protojson"

	protobundle "github.com/sigstore/protobuf-specs/gen/pb-go/bundle/v1"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	protorekor "github.com/sigstore/protobuf-specs/gen/pb-go/rekor/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
)

const (
	workflow = "https://github.com/tbhb-dev/afakt/.github/workflows/release.yml@refs/heads/main"
	actions  = "https://token.actions.githubusercontent.com"
	archive  = "the archive"
	// The error for bytes that the list does not name.
	otherBytes = "another size or digest"
)

func wantMismatch(field, expected, actual string) string {
	return "expected " + field + ` value "` + expected + `", got "` + actual + `"`
}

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

// verifyCase is what one archive and signature differ in from good ones.
type verifyCase struct {
	archive, want string
	strict        bool
	signing       signing
	signature     []byte
	release       func(*releaselist.Release)
}

func run(t *testing.T, sigstore *ca.VirtualSigstore, test verifyCase) {
	t.Helper()

	signature := sign(t, sigstore, test.signing)
	if test.signature != nil {
		signature = test.signature
	}

	release := listed()
	if test.release != nil {
		test.release(&release)
	}

	err := releasebundle.VerifyWith(sigstore, test.strict, release,
		strings.NewReader(cmp.Or(test.archive, archive)), signature)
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
		"wrong digest":     {archive: "the ARCHIVE", want: otherBytes},
		"other listed size": {want: otherBytes, release: func(r *releaselist.Release) {
			platform := r.Platforms["linux_amd64"]
			platform.Size++
			r.Platforms["linux_amd64"] = platform
		}},
		"no platform": {want: "no linux_amd64", release: func(r *releaselist.Release) {
			delete(r.Platforms, "linux_amd64")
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
		"signer that the list names": {
			signing: signing{identity: other},
			want:    wantMismatch("SAN", workflow, other),
			release: func(r *releaselist.Release) { r.Identity = other },
		},
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			run(t, sigstore, test)
		})
	}
}

// An archive that never ends must not fill the disk or hang the program.
func TestVerifyReadsNoFurtherThanOneByteTooMany(t *testing.T) {
	t.Parallel()

	source := io.MultiReader(strings.NewReader(archive+"!"), iotest.ErrReader(io.ErrNoProgress))

	err := releasebundle.VerifyWith(must(ca.NewVirtualSigstore()), false, listed(), source, nil)
	if err == nil || !strings.Contains(err.Error(), otherBytes) {
		t.Fatalf("got %v, want %q", err, otherBytes)
	}
}

// The canceled context keeps it off the network.
func TestVerifyWithoutTrustedRoot(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	source := strings.NewReader(archive)

	err := releasebundle.Verify(ctx, listed(), "linux_amd64", source, nil, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "get Sigstore's trusted root") {
		t.Fatalf("got %v, want no trusted root", err)
	}
}

func listed() releaselist.Release {
	sum := sha256.Sum256([]byte(archive))

	return releaselist.Release{
		Version: "v1", Commit: strings.Repeat("a", 40), Sequence: 1, Identity: workflow,
		Platforms: map[string]releaselist.Platform{"linux_amd64": {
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
