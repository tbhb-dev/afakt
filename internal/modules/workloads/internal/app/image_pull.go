// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const redactedToken = "[secret]"

// ImageToken is a token that reads afakt's private image. Formatting, logging,
// and encoding one never show it.
type ImageToken struct {
	// A function, because fmt prints what a pointer or a slice field holds.
	reveal func() []byte
}

// NewImageToken holds a copy of value.
func NewImageToken(value []byte) ImageToken {
	kept := slices.Clone(value)

	return ImageToken{reveal: func() []byte { return slices.Clone(kept) }}
}

// Reveal returns a copy of the token.
func (t ImageToken) Reveal() []byte {
	if t.reveal == nil {
		return nil
	}

	return t.reveal()
}

// Format covers every verb of fmt.
func (ImageToken) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redactedToken) }

// String implements fmt.Stringer.
func (ImageToken) String() string { return redactedToken }

// MarshalText covers encoding/json and other text encodings.
func (ImageToken) MarshalText() ([]byte, error) { return []byte(redactedToken), nil }

// LogValue implements slog.LogValuer.
func (ImageToken) LogValue() slog.Value { return slog.StringValue(redactedToken) }

// Secrets is what workloads ask of the module of secrets.
type Secrets interface {
	// GrantImagePull grants one pull of afakt's private image with the project's
	// packages token, with an audit entry before it returns. It fails with
	// [workloads.ErrNoImageToken] without a token that can read the image.
	GrantImagePull(ctx context.Context, projectID string) (ImageToken, error)
}

// Cache is the folder with the images that every workload on this computer shares.
type Cache interface {
	// Use keeps its cleanup away from dir until the caller calls release.
	Use(ctx context.Context, dir string) (release func(), err error)
	// Clean removes what's over the cache's size limit, unless somebody uses the cache.
	Clean(dir string) error
}

// Images downloads afakt's private image.
type Images interface {
	// Fetch puts the image that reference names, a tag or a digest, into the folder cache, after
	// it has checked who signed it. It returns the signed digest that the reference stands for,
	// and the image's files.
	Fetch(
		ctx context.Context, token ImageToken, cache, reference string,
	) (workloads.SignedImage, error)
	// Open opens a file of an image in the folder cache. part is a checked digest.
	Open(cache, part string) (workloads.ImagePart, error)
}

// Pull downloads afakt's private image with a project's packages token.
type Pull struct {
	Cache  Cache
	Images Images
	// Unsupported says why this computer can't run local workloads, which need the image.
	Unsupported error
}

// SignedImages pulls afakt's private image, and gives out the files of the images whose
// signature it has checked. It keeps that list in memory only.
type SignedImages struct {
	pull           Pull
	secrets        Secrets
	log            *slog.Logger
	project, cache string

	mu    sync.Mutex
	parts map[string][]string // By the digest that the signature covers.
}

// Signed returns what pulls into the folder cache, or nil if this server can't pull.
func (p Pull) Signed(secrets Secrets, log *slog.Logger, project, cache string) *SignedImages {
	if p.Unsupported != nil || cache == "" {
		return nil
	}

	return &SignedImages{
		pull: p, secrets: secrets, log: log, project: project, cache: cache,
		mu: sync.Mutex{}, parts: map[string][]string{},
	}
}

// Fetch puts the image that reference names, a tag or a digest, into the cache, and returns the
// signed digest. Each call takes a grant of its own, with an audit entry before the download.
// After the end of ctx, a failure is that end.
//
// An image without a good signature leaves the list, if reference is its digest. A refused tag
// removes nothing, because a failed pull returns no digest. An image also stays if the refusal
// comes while an older pull of its digest still cleans up. An instance is refused in both cases
// anyway, because each one pulls again.
func (s *SignedImages) Fetch(ctx context.Context, reference string) (string, error) {
	token, err := s.secrets.GrantImagePull(ctx, s.project)
	if err != nil {
		return "", errors.Join(err)
	}

	image, err := s.download(ctx, token, reference)
	// Before the end of ctx can take the refusal's place.
	if errors.Is(err, workloads.ErrImageUnsigned) {
		s.mu.Lock()
		delete(s.parts, reference)
		s.mu.Unlock()
	}

	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}

		return "", errors.Join(err)
	}

	// Outside the lock, because a cleanup can take long. Nothing else cleans the cache of a
	// server that never starts a local workload.
	err = s.pull.Cache.Clean(s.cache)
	if err != nil {
		s.log.WarnContext(ctx, "image cache not cleaned", "reason", err)
	}

	s.mu.Lock()
	s.parts[image.Digest] = image.Parts
	s.mu.Unlock()

	return image.Digest, nil
}

// Open opens a file of an image on the list. Any other digest is as unknown as one that the
// cache doesn't have.
func (s *SignedImages) Open(part string) (workloads.ImagePart, error) {
	if !s.listed(part) {
		var none workloads.ImagePart

		return none, &workloads.ImageError{Kind: workloads.ErrImageNotFound, Reason: ""}
	}

	file, err := s.pull.Images.Open(s.cache, part)

	return file, errors.Join(err)
}

func (s *SignedImages) listed(part string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, parts := range s.parts {
		if slices.Contains(parts, part) {
			return true
		}
	}

	return false
}

// download fetches the image while the cache's cleanup stays away.
func (s *SignedImages) download(
	ctx context.Context, token ImageToken, reference string,
) (workloads.SignedImage, error) {
	var none workloads.SignedImage

	release, err := s.pull.Cache.Use(ctx, s.cache)
	if err != nil {
		return none, errors.Join(err)
	}
	defer release()

	image, err := s.pull.Images.Fetch(ctx, token, s.cache, reference)

	return image, errors.Join(err)
}
