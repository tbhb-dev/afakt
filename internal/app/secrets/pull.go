// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
	"errors"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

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
	service        *Service
	project, cache string

	mu    sync.Mutex
	parts map[string][]string // By the digest that the signature covers.
}

// Signed returns what pulls into the folder cache, or nil if this server can't pull.
func (p Pull) Signed(service *Service, project, cache string) *SignedImages {
	if p.Unsupported != nil || cache == "" {
		return nil
	}

	return &SignedImages{
		pull: p, service: service, project: project, cache: cache,
		mu: sync.Mutex{}, parts: map[string][]string{},
	}
}

// Fetch puts the image that reference names, a tag or a digest, into the cache, and returns the
// signed digest. Each call takes a grant of its own, with an audit entry before the download.
// After the end of ctx, a failure is that end.
//
// An image without a good signature leaves the list, if reference is its digest. A refused tag
// removes nothing, because a failed pull returns no digest. An image also stays if the refusal
// comes while an older pull of its digest still cleans up. A start is refused in both cases
// anyway, because each one pulls again.
func (s *SignedImages) Fetch(ctx context.Context, reference string) (string, error) {
	grant, err := s.service.GrantImagePull(ctx, s.project)
	if err != nil {
		return "", err
	}

	image, err := s.download(ctx, port.NewSecretValue(grant.Value()), reference)
	// Before the end of ctx can take the refusal's place.
	if errors.Is(err, workload.ErrImageUnsigned) {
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
		s.service.log.WarnContext(ctx, "image cache not cleaned", "reason", err)
	}

	s.mu.Lock()
	s.parts[image.Digest] = image.Parts
	s.mu.Unlock()

	return image.Digest, nil
}

// Open opens a file of an image on the list. Any other digest is as unknown as one that the
// cache doesn't have.
func (s *SignedImages) Open(part string) (workload.ImagePart, error) {
	if !s.listed(part) {
		var none workload.ImagePart

		return none, &workload.ImageError{Kind: workload.ErrImageNotFound, Reason: ""}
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
	ctx context.Context, token port.SecretValue, reference string,
) (workload.SignedImage, error) {
	var none workload.SignedImage

	release, err := s.pull.Cache.Use(ctx, s.cache)
	if err != nil {
		return none, errors.Join(err)
	}
	defer release()

	image, err := s.pull.Images.Fetch(ctx, token, s.cache, reference)

	return image, errors.Join(err)
}
