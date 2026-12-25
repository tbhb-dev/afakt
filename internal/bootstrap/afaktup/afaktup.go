// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktup connects afaktup's use cases with this system.
package afaktup

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"

	"golang.org/x/mod/semver"

	"go.tbhb.dev/afakt/internal/adapter/outbound/bundlefetch"
	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasefeed"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	"go.tbhb.dev/afakt/internal/app/update"
	fileshost "go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
)

// VerifyFunc checks the signature of platform's bundle in release.
type VerifyFunc func(
	ctx context.Context, release releaselist.Release, platform string, signature []byte, dir string,
) error

// Source says where releases come from. Only a test has another one than
// [Published]: no flag or variable of afaktup changes it.
type Source struct {
	List      string // The address of the signed list.
	Root      []byte // The list's first root file.
	Transport http.RoundTripper
	Verify    VerifyFunc
}

// Published is the list of afakt's releases.
func Published(root []byte) Source {
	return Source{
		List: "https://releases.tbhb.dev/afakt", Root: root,
		Transport: nil, Verify: releasebundle.Verify, // Nil is the default transport.
	}
}

// New returns the use cases for the user in the environment.
func New(source Source, environment programs.Lookup) (update.Updater, error) {
	var updater update.Updater

	folders, err := host.Driver{}.Folders(environment)
	if err != nil {
		return updater, errors.Join(err)
	}

	inst := installation.New(folders, host.Driver{})
	updater.Programs = installed{inst}
	updater.Releases = list{source, inst}

	return updater, nil
}

type list struct {
	source Source
	inst   installation.Installation
}

//nolint:ireturn // As the port does.
func (l list) Newest(ctx context.Context) (update.Release, error) {
	dir := filepath.Join(l.inst.State(), "releases")

	//nolint:forbidigo // releasefeed limits each request. See tbhb-dev/afakt#918.
	var client http.Client

	client.Transport = l.source.Transport

	err := fileshost.New().MakePrivate(dir)
	if err != nil {
		return nil, errors.Join(err)
	}

	reader, err := releasefeed.New(dir, l.source.List, l.source.Root, &client)
	if err != nil {
		return nil, errors.Join(err)
	}

	found, err := reader.Newest(ctx)

	return release{l, found}, errors.Join(err)
}

type release struct {
	from   list
	listed releaselist.Release
}

func (r release) Version() string { return r.listed.Version }

func (r release) Newer(version string) bool { return semver.Compare(r.listed.Version, version) > 0 }

func (r release) Verify(ctx context.Context) error {
	platform := host.Driver{}.Platform()
	fetcher := bundlefetch.Fetcher{Transport: r.from.source.Transport}

	signature, err := fetcher.Signature(ctx, r.listed, platform)
	if err != nil {
		return fmt.Errorf("download the signature: %w", err)
	}

	return r.from.source.Verify(ctx, r.listed, platform, signature,
		filepath.Join(r.from.inst.State(), "sigstore"))
}

type installed struct{ installation.Installation }

//nolint:wrapcheck // The use case wraps it.
func (i installed) Current() (string, error) { return i.Linked(installation.Current) }

//nolint:wrapcheck // The use case wraps it.
func (i installed) Updater() (string, error) { return i.Linked(installation.Updater) }
