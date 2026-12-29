// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktup connects afaktup's use cases with this system.
package afaktup

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/bundlefetch"
	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasefeed"
	"go.tbhb.dev/afakt/internal/app/update"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
	services "go.tbhb.dev/afakt/internal/driver/service/host"
)

// Source says where releases come from. Without a List it's the published one,
// whatever else it has. Only a test has another one: no flag or variable of afaktup
// changes it.
type Source struct {
	List      string            // The address of the signed list.
	Root      []byte            // The list's first root file.
	Transport http.RoundTripper // Nil is the default one.
	Verifier  update.Verifier   // Nil checks for the signature of afakt's release workflow.
}

// New returns the use cases for the user in the environment. notices gets what a
// person should know while a command runs. limit is the updater's Limit.
func New(
	source Source, environment programs.Lookup, notices update.Notices,
	limit func(context.Context) (context.Context, context.CancelFunc),
) (update.Updater, error) {
	if source.List == "" {
		list, root := releasefeed.Published()
		source = Source{List: list, Root: root, Transport: nil, Verifier: nil}
	}

	folders, err := host.Driver{}.Folders(environment)
	if err != nil {
		return update.Updater{}, errors.Join(err)
	}

	inst := installation.New(folders, host.Driver{})
	path, _ := environment("PATH")

	verifier := source.Verifier
	if verifier == nil {
		verifier = releasebundle.New(inst.TrustDir())
	}

	return update.Updater{
		Releases: releasefeed.Feed{
			Folder: inst.ReleasesDir(),
			List:   source.List, Root: source.Root, Transport: source.Transport,
		},
		Bundles:  bundlefetch.Fetcher{Transport: source.Transport},
		Verifier: verifier, Installation: inst, State: inst.Record(), Notices: notices,
		Schedule: installation.Schedule{Installation: inst, Services: services.New()},
		Platform: host.Driver{}.Platform(), Path: path, Now: time.Now,
		Limit: limit,
	}, nil
}
