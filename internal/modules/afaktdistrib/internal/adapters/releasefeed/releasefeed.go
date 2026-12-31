// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releasefeed reads the signed list of releases that releaselist writes.
package releasefeed

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/fetcher"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"

	_ "embed"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// The three ways in which reading the list fails. Any other error is local, such
// as a state directory that can't be written.
var (
	ErrNetwork = errors.New("could not download the release list")
	ErrExpired = errors.New("the release list has expired")
	ErrInvalid = errors.New("the release list or its signatures are wrong")

	errList  = errors.New("no list of releases")
	errSetup = errors.New("the release list needs an https URL")
)

const (
	channel, latest = "dev", "dev/latest.json"
	// Each file has to arrive within requestTimeout.
	requestTimeout = 30 * time.Second
	// A host follows any number of roots that it has missed.
	rootRotations = 1 << 20
)

// go-tuf's errors, which the reader tells apart or makes itself.
var _ error = (*metadata.ErrBadVersionNumber)(nil)

var _ error = (*metadata.ErrDownloadLengthMismatch)(nil)

var _ error = (*metadata.ErrExpiredMetadata)(nil)

//go:embed 1.root.json
var publishedRoot []byte

// Published returns the address of the list of afakt's releases, and a copy of its
// first root file.
func Published() (string, []byte) {
	return "https://releases.tbhb.dev/afakt", bytes.Clone(publishedRoot)
}

// Feed is a list of releases that nobody has opened yet.
type Feed struct {
	Folder    string            // Keeps the list's metadata between runs, and may be missing.
	List      string            // The address of the signed list.
	Root      []byte            // The list's first root file, or any later one.
	Transport http.RoundTripper // Nil is the default one.
}

// Newest opens the list, and returns the newest release of the channel dev.
func (f Feed) Newest(ctx context.Context) (release.Release, error) {
	var (
		none   release.Release
		client http.Client //nolint:forbidigo // New gives this client a limit for each request.
	)

	client.Transport = f.Transport

	err := files.MakePrivate(f.Folder)
	if err != nil {
		return none, errors.Join(err)
	}

	reader, err := New(f.Folder, f.List, f.Root, &client)
	if err != nil {
		return none, err
	}

	return reader.Newest(ctx)
}

// Reader reads one list of releases.
type Reader struct {
	stateDir, baseURL string
	root              []byte
	//nolint:forbidigo // New limits each request to 30 seconds.
	client http.Client
}

// New prepares a reader of the list at baseURL. root is the list's first root
// file, or any later one, and stateDir keeps the metadata between runs. A nil
// client is the default one.
//
//nolint:forbidigo // It limits each request to 30 seconds.
func New(stateDir, baseURL string, root []byte, client *http.Client) (*Reader, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme != "https" {
		return nil, errors.Join(errSetup, err)
	}

	bounded := *cmp.Or(client, new(http.Client))

	if bounded.Timeout <= 0 || bounded.Timeout > requestTimeout {
		bounded.Timeout = requestTimeout
	}

	bounded.Transport = secure{cmp.Or(bounded.Transport, http.DefaultTransport)}

	return &Reader{stateDir, baseURL, root, bounded}, nil
}

// secure refuses a request without TLS, which only a redirect can ask for.
type secure struct{ next http.RoundTripper }

func (s secure) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != "https" {
		return nil, errSetup
	}

	return s.next.RoundTrip(request) //nolint:wrapcheck // As a transport does.
}

// Newest refreshes the list and returns the newest release of the channel dev. It
// takes it from the signed dev role, which holds what each descriptor file says.
func (r *Reader) Newest(ctx context.Context) (release.Release, error) {
	var found release.Release

	client, err := r.refresh(ctx)
	if err != nil {
		return found, classify(client, err)
	}

	seen := filepath.Join(r.stateDir, channel+".json")
	// Without one there is nothing to compare.
	old, _ := os.ReadFile(filepath.Clean(seen))

	// This loads the dev role, which lists every release.
	_, err = client.GetTargetInfoContext(ctx, latest)
	if err == nil {
		err = notOlder(client.GetTrustedMetadataSet(), seen, old)
	}

	dev := client.GetTrustedMetadataSet().Targets[channel]
	if err != nil || dev == nil {
		// The error of an expired list stays on one line.
		if !errors.Is(err, &metadata.ErrExpiredMetadata{Msg: ""}) {
			err = errors.Join(errList, err)
		}

		return found, classify(client, err)
	}

	found = newest(dev.Signed.Targets)
	if found.Sequence == 0 {
		return found, fmt.Errorf("%w: %w", ErrInvalid, errList)
	}

	return found, nil
}

// newest returns the release with the highest sequence.
func newest(files map[string]*metadata.TargetFiles) release.Release {
	var found release.Release

	for _, file := range files {
		var listed struct {
			Release release.Release `json:"release"`
		}

		if file.Custom != nil && json.Unmarshal(*file.Custom, &listed) == nil &&
			listed.Release.Sequence > found.Sequence {
			found = listed.Release
		}
	}

	return found
}

// refresh brings the metadata in the state directory up to date.
func (r *Reader) refresh(ctx context.Context) (*updater.Updater, error) {
	err := repair(r.stateDir)
	if err != nil {
		return nil, err
	}

	cfg, err := config.New(r.baseURL+"/metadata", newestRoot(r.stateDir, r.root))
	if err != nil {
		return nil, fmt.Errorf("configure: %w", err)
	}

	cfg.LocalMetadataDir, cfg.LocalTargetsDir = r.stateDir, r.stateDir
	cfg.RemoteTargetsURL = r.baseURL + "/targets"
	cfg.Fetcher = web{fetcher.NewDefaultFetcher().NewFetcherWithHTTPClient(&r.client)}
	cfg.MaxRootRotations = rootRotations // go-tuf limits the size of each file.

	client, err := updater.NewContext(ctx, cfg)
	if err == nil {
		err = client.RefreshContext(ctx)
	}

	return client, err //nolint:wrapcheck // The caller classifies it.
}

// web marks the errors of downloads, apart from a file over its limit.
type web struct{ *fetcher.DefaultFetcher }

func (n web) DownloadFileContext(ctx context.Context, path string, limit int64) ([]byte, error) {
	data, err := n.DefaultFetcher.DownloadFileContext(ctx, path, limit)
	if err != nil && !errors.Is(err, &metadata.ErrDownloadLengthMismatch{Msg: ""}) {
		err = fmt.Errorf("%w: %w", ErrNetwork, named(path, err))
	}

	return data, err
}

// named adds the host of address to the error of a download that lacks it, as when
// an answer breaks off. After a redirect, it keeps only the host of the new address,
// whose query can have a token.
func named(address string, err error) error {
	var (
		request *url.Error
		status  *metadata.ErrDownloadHTTP
	)

	switch {
	case err == nil || errors.As(err, &status):
	case !errors.As(err, &request):
		return fmt.Errorf("%s: %w", hostOf(address), err)
	case request.URL != address:
		request.URL = hostOf(request.URL)
	}

	return err
}

func hostOf(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return "an unreadable address"
	}

	return strings.TrimSuffix(parsed.Host, ":443")
}

// classify says which of the four ways err is, unless it is a local one. client
// is the one that found an expired file.
func classify(client *updater.Updater, err error) error {
	var file *os.PathError

	var move *os.LinkError

	kind := ErrInvalid

	switch {
	case err == nil || errors.Is(err, ErrNetwork) ||
		errors.As(err, &file) || errors.As(err, &move):
		return err
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		kind = ErrNetwork
	case errors.Is(err, &metadata.ErrExpiredMetadata{Msg: ""}):
		return expired(client.GetTrustedMetadataSet(), err)
	}

	return fmt.Errorf("%w: %w", kind, err)
}

// expired adds the times that tell an old list from a wrong clock. go-tuf puts
// these three files into its trusted set only after it has checked their
// signatures, and compares their expiry with RefTime.
func expired(set trustedmetadata.TrustedMetadata, err error) error {
	var until time.Time

	switch {
	case set.Root.Signed.IsExpired(set.RefTime):
		until = set.Root.Signed.Expires
	case set.Timestamp != nil && set.Timestamp.Signed.IsExpired(set.RefTime):
		until = set.Timestamp.Signed.Expires
	case set.Snapshot != nil && set.Snapshot.Signed.IsExpired(set.RefTime):
		until = set.Snapshot.Signed.Expires
	}

	valid := ""
	if !until.IsZero() {
		valid = "valid until " + until.UTC().Format(time.RFC3339) + ", "
	}

	return fmt.Errorf("%w (%scomputer clock %s; check the clock or wait for a renewed list): %w",
		ErrExpired, valid, set.RefTime.UTC().Format(time.RFC3339), err)
}
