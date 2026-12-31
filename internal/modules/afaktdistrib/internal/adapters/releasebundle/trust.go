// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/fetcher"
)

const trustLimit = time.Minute

// trustedRoot refreshes the trusted root from mirror. When that fails, it takes
// the one saved in dir, but only while its TUF metadata has not expired: an
// older one could keep a revoked key trusted for as long as someone blocks the
// mirror.
//
//nolint:forbidigo // trustLimit ends all requests after a minute.
func trustedRoot(
	ctx context.Context, dir, mirror string, anchor []byte,
) (*root.TrustedRoot, error) {
	// A mirror that hangs leaves time for the rest of the caller's work.
	ctx, cancel := context.WithTimeout(ctx, trustLimit)
	defer cancel()

	// sigstore-go passes no context to its requests.
	download := web{fetcher.NewDefaultFetcher()}

	var client http.Client

	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		return http.DefaultTransport.RoundTrip(r.WithContext(ctx))
	})

	download.SetHTTPClient(&client)

	options := tuf.DefaultOptions().WithCachePath(dir).WithRepositoryBaseURL(mirror).
		WithRoot(anchor).WithFetcher(download)

	trusted, err := root.FetchTrustedRootWithOptions(options)
	if err == nil {
		return trusted, nil
	}

	saved, savedErr := root.FetchTrustedRootWithOptions(options.WithForceCache())
	if savedErr != nil {
		// savedErr repeats err: without a current copy, the client refreshes again.
		return nil, fmt.Errorf("refresh, with no current copy saved: %w", err)
	}

	return saved, nil
}

// web names the host in the errors of downloads.
type web struct{ *fetcher.DefaultFetcher }

func (w web) DownloadFileContext(ctx context.Context, path string, limit int64) ([]byte, error) {
	data, err := w.DefaultFetcher.DownloadFileContext(ctx, path, limit)

	return data, named(path, err)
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

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }
