// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releasebundletest makes image signatures from a virtual Sigstore.
package releasebundletest

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sigstore/sigstore-go/pkg/testing/ca"
	"github.com/sigstore/sigstore-go/pkg/tlog"
	"google.golang.org/protobuf/encoding/protojson"

	protobundle "github.com/sigstore/protobuf-specs/gen/pb-go/bundle/v1"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	protodsse "github.com/sigstore/protobuf-specs/gen/pb-go/dsse"
	protorekor "github.com/sigstore/protobuf-specs/gen/pb-go/rekor/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
)

const (
	// ImageIssuer is the OIDC issuer expected for afakt's private image.
	ImageIssuer = "https://token.actions.githubusercontent.com"
	// ImageIdentity is the workflow identity expected for afakt's private image.
	ImageIdentity = "https://github.com/tbhb-dev/tbhbdev-private/" +
		".github/workflows/afakt-workload-agents.yml@refs/heads/main"
)

// ImageSigner signs in-toto cosign statements under a virtual Sigstore root.
type ImageSigner struct {
	sigstore *ca.VirtualSigstore
}

// NewImageSigner creates a fresh virtual Sigstore trust root for one test.
func NewImageSigner(tb testing.TB) *ImageSigner {
	tb.Helper()

	return &ImageSigner{sigstore: must(ca.NewVirtualSigstore())}
}

// Verify checks bundles against this signer's root using releasebundle's real
// image signer policy.
func (s *ImageSigner) Verify(
	ctx context.Context, digest string, bundles [][]byte, _ string,
) error {
	return errors.Join(releasebundle.VerifyImageFromRoot(ctx, s.sigstore, digest, bundles))
}

// Sign returns a Sigstore bundle for an in-toto cosign sign statement covering
// digest, signed by identity and issuer and logged in the virtual Rekor log.
func (s *ImageSigner) Sign(tb testing.TB, digest, identity, issuer string) []byte {
	tb.Helper()

	const validWithin = 5 * time.Minute // Match VirtualSigstore.Attest.

	payload := fmt.Appendf(nil,
		`{"_type":"https://in-toto.io/Statement/v1",`+
			`"subject":[{"digest":{"sha256":%q},"annotations":{}}],`+
			`"predicateType":"https://sigstore.dev/cosign/sign/v1","predicate":{}}`,
		strings.TrimPrefix(digest, "sha256:"),
	)
	entity := must(s.sigstore.AttestAtTime(
		identity, issuer, payload, time.Now().Add(validWithin), true,
	))
	entry := must(entity.TlogEntries())[0].TransparencyLogEntry()
	entry.KindVersion = &protorekor.KindVersion{Kind: "dsse", Version: "0.0.1"}
	entry.InclusionPromise = &protorekor.InclusionPromise{
		SignedEntryTimestamp: must(s.sigstore.RekorSignPayload(tlog.RekorPayload{
			Body:           base64.StdEncoding.EncodeToString(entry.GetCanonicalizedBody()),
			IntegratedTime: entry.GetIntegratedTime(),
			LogIndex:       entry.GetLogIndex(),
			LogID:          hex.EncodeToString(entry.GetLogId().GetKeyId()),
		})),
	}

	material := &protobundle.VerificationMaterial{
		Content: &protobundle.VerificationMaterial_Certificate{
			Certificate: &protocommon.X509Certificate{
				RawBytes: must(entity.VerificationContent()).Certificate().Raw,
			},
		},
		TimestampVerificationData: &protobundle.TimestampVerificationData{
			Rfc3161Timestamps: []*protocommon.RFC3161SignedTimestamp{
				{SignedTimestamp: must(entity.Timestamps())[0]},
			},
		},
		TlogEntries: []*protorekor.TransparencyLogEntry{entry},
	}
	envelope := &protodsse.Envelope{
		Payload:     payload,
		PayloadType: "application/vnd.in-toto+json",
		Signatures: []*protodsse.Signature{
			{Sig: must(entity.SignatureContent()).Signature(), Keyid: ""},
		},
	}

	return must(protojson.Marshal(&protobundle.Bundle{
		MediaType:            "application/vnd.dev.sigstore.bundle.v0.3+json",
		VerificationMaterial: material,
		Content:              &protobundle.Bundle_DsseEnvelope{DsseEnvelope: envelope},
	}))
}

//nolint:ireturn // Returns the caller's value.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}

	return value
}
