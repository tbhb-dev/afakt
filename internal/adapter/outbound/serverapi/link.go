// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	bundleLimit = 3 * time.Minute  // Until the answer starts. The server gives Git 2 of them.
	quietLimit  = 30 * time.Second // Without a byte of the body.

	// The commit in the person's repository, and the one that the bundle has of it.
	sourceHeader = "Afakt-Repository-Source"
	commitHeader = "Afakt-Repository-Commit"
)

var (
	errQuiet    = errors.New("the afakt server went silent")
	errNoBundle = errors.New("the afakt server's answer isn't the launch's repository")
)

// NewLink returns a client for link.sock, where the server takes requests from workers
// and supervisors of any version.
func NewLink(socket func() (string, error)) *Client {
	client := New("", socket)
	client.protocols = new(http.Protocols)
	client.protocols.SetUnencryptedHTTP2(true)

	return client
}

// LaunchRepository downloads a bundle of the commit that a launch names. It returns the
// whole bundle or an error. The caller closes the bundle's file, which has no name.
func (c *Client) LaunchRepository(
	ctx context.Context, launchID, commit string,
) (workload.BundleInfo, io.ReadSeekCloser, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	quiet := time.AfterFunc(bundleLimit, func() { cancel(errQuiet) })
	defer quiet.Stop()

	info, file, err := c.download(ctx, launchID, commit, quiet)
	if err != nil && ctx.Err() != nil {
		err = context.Cause(ctx)
	}

	if err != nil {
		return workload.BundleInfo{}, nil, fmt.Errorf("download the repository: %w", err)
	}

	return info, file, nil
}

func (c *Client) download(
	ctx context.Context, launchID, commit string, quiet *time.Timer,
) (workload.BundleInfo, *os.File, error) {
	var info workload.BundleInfo

	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://afakt/v1/agent-launches/"+url.PathEscape(launchID)+"/repository", http.NoBody)
	if err != nil {
		return info, nil, fmt.Errorf("make the request: %w", err)
	}

	conn, err := c.open(ctx)
	if err != nil {
		return info, nil, err
	}
	defer func() { _ = conn.Close() }()

	response, err := c.transport(conn).RoundTrip(request)
	if err != nil {
		return info, nil, fmt.Errorf("ask the server: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	info, err = describe(response, commit)
	if err != nil {
		return info, nil, err
	}

	file, err := unnamed()
	if err != nil {
		return info, nil, err
	}

	// A body that's shorter than its length is an error.
	quiet.Reset(quietLimit)

	_, err = io.Copy(io.MultiWriter(file, heard{quiet}), response.Body)
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}

	if err != nil {
		_ = file.Close()

		return info, nil, fmt.Errorf("copy the bundle: %w", err)
	}

	return info, file, nil
}

// describe returns what an answer says about its bundle, which has to be one of commit.
func describe(response *http.Response, commit string) (workload.BundleInfo, error) {
	var info workload.BundleInfo

	info.Size = response.ContentLength
	info.Source, info.Commit = response.Header.Get(sourceHeader), response.Header.Get(commitHeader)
	info.Format = workload.CommitFormat(info.Commit)

	if response.StatusCode != http.StatusOK || info.Size <= 0 || info.Source != commit ||
		info.Format == "" || info.Format != workload.CommitFormat(commit) {
		return info, fmt.Errorf(
			"%w: status %d, %d bytes",
			errNoBundle,
			response.StatusCode,
			info.Size,
		)
	}

	return info, nil
}

// unnamed returns a new file that's gone once it's closed.
func unnamed() (*os.File, error) {
	file, err := os.CreateTemp("", "afakt-bundle-*")
	if err != nil {
		return nil, fmt.Errorf("create the bundle's file: %w", err)
	}

	err = os.Remove(file.Name())
	if err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("take the name off the bundle's file: %w", err)
	}

	return file, nil
}

// heard gives quiet its whole time again after each part of a body.
type heard struct{ quiet *time.Timer }

func (h heard) Write(data []byte) (int, error) {
	h.quiet.Reset(quietLimit)

	return len(data), nil
}
