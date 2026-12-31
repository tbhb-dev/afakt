// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"fmt"

	"github.com/distribution/reference"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// PublicImages starts the names of afakt's published base images.
const PublicImages = "ghcr.io/tbhb-dev/afakt"

// DefaultImage is the image of a workload whose caller names none.
const DefaultImage = PublicImages + "-base-alpine:latest"

// NormalizeImage turns a Docker-style image reference into a canonical registry
// reference with a tag or digest. The error never repeats raw.
func NormalizeImage(raw string) (string, error) {
	ref, err := reference.ParseDockerRef(raw)
	if err != nil {
		return "", fmt.Errorf("%w; e.g. debian:stable", workloads.ErrImageReference)
	}

	return ref.String(), nil
}

// BaseReference names the newest published base image of a distribution under
// prefix. Unlike the VM image, it's an ordinary container image that fits every
// afakt.
func BaseReference(prefix, base string) string { return prefix + "-base-" + base + ":latest" }

// BuiltInBase says which published base image a workload's image name asks for,
// if it asks for one.
func BuiltInBase(image string) (string, bool) {
	switch image {
	case "", "alpine", "base-alpine", DefaultImage:
		return "alpine", true
	case "ubuntu", "base-ubuntu", PublicImages + "-base-ubuntu:latest":
		return "ubuntu", true
	}

	return "", false
}

// ImageLocation is the full registry reference of the image that a workload's
// caller wrote: a published base image for its short names, and else the
// reference as Docker reads it.
func ImageLocation(written string) (string, error) {
	if base, builtIn := BuiltInBase(written); builtIn {
		return BaseReference(PublicImages, base), nil
	}

	return NormalizeImage(written)
}

// PinnedImage is the reference that a worker pulls: the repository that written
// stands for, at exactly digest.
func PinnedImage(written, digest string) (string, error) {
	location, err := ImageLocation(written)
	if err != nil {
		return "", err
	}

	named, err := reference.ParseNormalizedNamed(location)
	if err != nil {
		return "", fmt.Errorf("%w: %w", workloads.ErrImageReference, err)
	}

	return reference.TrimNamed(named).String() + "@" + digest, nil
}
