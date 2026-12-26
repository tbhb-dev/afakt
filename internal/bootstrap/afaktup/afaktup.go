// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktup connects afaktup's use cases with this system.
package afaktup

import (
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/bundlefetch"
	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasefeed"
	"go.tbhb.dev/afakt/internal/app/update"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
)

// Source says where releases come from. Only a test has another one than
// [Published]: no flag or variable of afaktup changes it.
type Source struct {
	List      string // The address of the signed list.
	Root      []byte // The list's first root file.
	Transport http.RoundTripper
	Verifier  update.Verifier // Nil checks for the signature of afakt's release workflow.
}

// Published is the list of afakt's releases.
func Published(root []byte) Source {
	return Source{
		List: "https://releases.tbhb.dev/afakt", Root: root,
		Transport: nil, Verifier: nil, // Nil is the default transport.
	}
}

// New returns the use cases for the user in the environment. notices gets what a
// person should know while a command runs.
func New(
	source Source, environment programs.Lookup, notices update.Notices,
) (update.Updater, error) {
	folders, err := host.Driver{}.Folders(environment)
	if err != nil {
		return update.Updater{}, errors.Join(err)
	}

	inst := installation.New(folders, host.Driver{})
	path, _ := environment("PATH")

	verifier := source.Verifier
	if verifier == nil {
		verifier = releasebundle.New(filepath.Join(inst.State(), "sigstore"))
	}

	return update.Updater{
		Releases: releasefeed.Feed{
			Folder: filepath.Join(inst.State(), "releases"),
			List:   source.List, Root: source.Root, Transport: source.Transport,
		},
		Bundles:  bundlefetch.Fetcher{Transport: source.Transport},
		Verifier: verifier, Installation: inst, State: inst.Record(), Notices: notices,
		Platform: host.Driver{}.Platform(), Path: path, Now: time.Now,
	}, nil
}
