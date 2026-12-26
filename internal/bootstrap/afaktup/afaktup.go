// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktup connects afaktup's use cases with this system.
package afaktup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/mod/semver"

	"go.tbhb.dev/afakt/internal/adapter/outbound/bundlefetch"
	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasefeed"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	"go.tbhb.dev/afakt/internal/app/update"
	"go.tbhb.dev/afakt/internal/driver/files"
	fileshost "go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
	"go.tbhb.dev/afakt/internal/driver/service"
	services "go.tbhb.dev/afakt/internal/driver/service/host"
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

// New returns the use cases for the user in the environment. notice gets what a
// person should know while a command runs.
func New(
	source Source, environment programs.Lookup, notice func(string),
) (update.Updater, error) {
	var updater update.Updater

	folders, err := host.Driver{}.Folders(environment)
	if err != nil {
		return updater, errors.Join(err)
	}

	inst := installation.New(folders, host.Driver{})
	here := installed{inst, notice}
	updater.Programs, updater.Folders = here, here
	updater.Releases = list{source, inst, notice}
	updater.State = stateFile{filepath.Join(inst.State(), "last-run.json")}
	updater.Schedule = schedule{inst}
	updater.Now = time.Now
	updater.Notice = notice

	return updater, nil
}

// stateFile keeps the record of the last run.
type stateFile struct{ path string }

// Load returns an empty record for one that can't be read or makes no sense, so
// that no file on an unattended host can stop the updates.
func (s stateFile) Load() update.Record {
	var saved, none update.Record

	data, err := os.ReadFile(s.path)
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.Failures < 0 {
		return none
	}

	return saved
}

func (s stateFile) Save(record update.Record) error {
	data, err := json.Marshal(record)
	if err == nil {
		err = fileshost.New().MakePrivate(filepath.Dir(s.path))
	}

	if err == nil {
		err = files.Replace(s.path, data)
	}

	return errors.Join(err)
}

type list struct {
	source Source
	inst   installation.Installation
	notice func(string)
}

var errVersion = errors.New("invalid release version")

//nolint:ireturn // As the port does.
func (l list) Newest(ctx context.Context) (update.Release, error) {
	dir := filepath.Join(l.inst.State(), "releases")

	//nolint:forbidigo // releasefeed limits each request.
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
	if err != nil {
		return nil, errors.Join(err)
	}

	if !semver.IsValid(found.Version) {
		return nil, fmt.Errorf("%w: %.100q", errVersion, found.Version)
	}

	return release{l, found}, nil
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

func (r release) Install(ctx context.Context) error {
	const megabyte = 1_000_000

	platform := host.Driver{}.Platform()
	r.from.notice(fmt.Sprintf("downloading %s (%d MB)",
		r.listed.Version, r.listed.Platforms[platform].Size/megabyte))

	folder, err := r.from.inst.Staging()
	if err != nil {
		return errors.Join(err)
	}

	// Also after a failure, so that a full disk gets its space back.
	defer func() { _ = os.RemoveAll(folder) }()

	path := filepath.Join(folder, "bundle")
	fetcher := bundlefetch.Fetcher{Transport: r.from.source.Transport}

	err = fetcher.Archive(ctx, r.listed, platform, path)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}

	archive, err := os.Open(path) //nolint:gosec // In the installation's own folder.
	if err == nil {
		err = errors.Join(r.from.inst.Add(r.listed.Version, archive), archive.Close())
	}

	return errors.Join(err)
}

type installed struct {
	installation.Installation

	notice func(string)
}

func (i installed) Lock(ctx context.Context) (func(), error) {
	//nolint:wrapcheck // The use case wraps it.
	return i.Installation.Lock(ctx, func() { i.notice("waiting for another afaktup") })
}

func (i installed) Clean(next string) {
	_, err := i.Staging()

	err = errors.Join(err, i.Installation.Clean(next))
	if err != nil {
		i.notice("warning: " + err.Error())
	}
}

func (i installed) UseCurrent(ctx context.Context, version string) error {
	err := i.TryPrograms(ctx, version)
	if err == nil {
		err = i.Use(installation.Current, version)
	}

	return errors.Join(err)
}

func (i installed) UseUpdater(ctx context.Context, version string) error {
	err := i.TryCheck(ctx, version)
	if err == nil {
		err = i.Use(installation.Updater, version)
	}

	return errors.Join(err)
}

func (i installed) LinkCurrent() error {
	err := i.Installation.LinkCurrent()

	hidden := i.Hidden(os.Getenv("PATH"))
	if err == nil && hidden != "" {
		i.notice("warning: " + hidden)
	}

	return errors.Join(err)
}

func (i installed) Current() (string, error) {
	version, err := i.LinkedHere(installation.Current)

	return version, errors.Join(err)
}

func (i installed) Updater() (string, error) {
	version, err := i.LinkedHere(installation.Updater)

	return version, errors.Join(err)
}

func (i installed) Scheduled() (string, error) {
	version, err := i.LinkedHere(installation.Scheduled)

	return version, errors.Join(err)
}

func (i installed) UseScheduled(version string) error {
	return errors.Join(i.Use(installation.Scheduled, version))
}

// HandOver shows what the other afaktup says on standard error, so that standard
// output still has one line with the version.
func (i installed) HandOver(ctx context.Context, version string) error {
	//nolint:wrapcheck // It names the version.
	return i.Installation.HandOver(ctx, version, os.Stderr)
}

// name is what a person calls the job.
const name = "updater"

type schedule struct{ installation.Installation }

func (s schedule) Enable(ctx context.Context) (string, error) {
	note, err := services.New().Enable(ctx, service.Job{
		Name: name, Command: []string{s.ScheduledCommand(), "update"}, Every: update.Interval,
	})

	return note, errors.Join(err)
}

func (schedule) Disable(ctx context.Context) error {
	return errors.Join(services.New().Disable(ctx, name))
}
