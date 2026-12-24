// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/theupdateframework/go-tuf/v2/metadata/fetcher"
)

const trustLimit = time.Minute

// trustedRoot refreshes the trusted root from mirror. When that fails, it takes
// the one saved in dir, but only while its TUF metadata has not expired: an
// older one could keep a revoked key trusted for as long as someone blocks the
// mirror.
//
//nolint:forbidigo // Older than the check. See tbhb-dev/afakt#918.
func trustedRoot(
	ctx context.Context, dir, mirror string, anchor []byte,
) (*root.TrustedRoot, error) {
	// A mirror that hangs leaves time for the rest of the caller's work.
	ctx, cancel := context.WithTimeout(ctx, trustLimit)
	defer cancel()

	// sigstore-go passes no context to its requests.
	download := fetcher.NewDefaultFetcher()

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

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }
