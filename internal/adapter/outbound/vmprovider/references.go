// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"oras.land/oras-go/v2/registry"
)

// The rules that say which image a name stands for. They touch neither a
// registry nor a VM.

const publicImages = "ghcr.io/tbhb-dev/afakt"

var errImageRef = errors.New("invalid image reference")

// NormalizeImage turns a Docker-style image reference into a canonical registry
// reference with a tag or digest. The error never repeats raw.
func NormalizeImage(raw string) (string, error) {
	if raw == "" || strings.Contains(raw, "://") ||
		strings.ContainsAny(raw, " \t\r\n") {
		return "", fmt.Errorf("%w: %w", errImageRef, os.ErrInvalid)
	}

	ref, err := registry.ParseReference(defaultRegistry(raw))
	if err != nil {
		return "", fmt.Errorf("%w: %w", errImageRef, os.ErrInvalid)
	}

	if ref.Registry == "docker.io" && !strings.Contains(ref.Repository, "/") {
		ref.Repository = "library/" + ref.Repository
	}

	if ref.Reference == "" {
		ref.Reference = "latest"
	}

	return ref.String(), nil
}

func defaultRegistry(raw string) string {
	first, rest, hasSlash := strings.Cut(raw, "/")
	if !hasSlash || (!strings.ContainsAny(first, ".:") && first != "localhost") {
		return "docker.io/" + raw
	}

	if first == "index.docker.io" || first == "registry-1.docker.io" {
		return "docker.io/" + rest
	}

	return raw
}

// vmReference names the newest published VM archive for arch.
func vmReference(prefix, arch string) string { return prefix + "-vm-base-" + arch + ":latest" }

// baseReference names the newest published base image of a distribution.
func baseReference(prefix, base string) string { return prefix + "-base-" + base + ":latest" }

// builtInBase says which published base image a workload's image name asks for,
// if it asks for one.
func builtInBase(image string) (string, bool) {
	switch image {
	case "", "alpine", "base-alpine", publicImages + "-base-alpine:latest":
		return "alpine", true
	case "ubuntu", "base-ubuntu", publicImages + "-base-ubuntu:latest":
		return "ubuntu", true
	}

	return "", false
}
