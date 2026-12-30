// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sdk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const (
	uploadTimeout = 100 * time.Millisecond
	uploadContent = "abcdef"
	testAddress   = "http://afakt"
)

type uploadTransport func(*http.Request) (*http.Response, error)

func (send uploadTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return send(request)
}

func TestUploadTimeLimit(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		delay time.Duration
		want  error
	}{
		{name: "steady bytes", delay: uploadTimeout / 4, want: nil},
		{name: "stalled upload", delay: 2 * uploadTimeout, want: context.DeadlineExceeded},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				checkUpload(t, test.delay, test.want)
			})
		})
	}
}

func checkUpload(t *testing.T, delay time.Duration, want error) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()

	go writeUpload(ctx, writer, delay)

	transport := &uploadReceiver{received: "", elapsed: 0}
	client := &Client{url: testAddress, through: transport, timeout: uploadTimeout, size: maxAnswer}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.URL(), reader)
	if err != nil {
		panic(err)
	}

	response, err := client.Do(request)
	if err == nil {
		defer func() { _ = response.Body.Close() }()
	}

	if want != nil {
		if !errors.Is(err, want) || transport.received != uploadContent[:1] {
			t.Fatalf("stalled after %q: %v", transport.received, err)
		}

		return
	}

	if err != nil || transport.received != uploadContent || transport.elapsed <= uploadTimeout {
		t.Errorf(
			"upload completed in %s with %q, error %v",
			transport.elapsed,
			transport.received,
			err,
		)
	}
}

type uploadReceiver struct {
	received string
	elapsed  time.Duration
}

func (u *uploadReceiver) RoundTrip(request *http.Request) (*http.Response, error) {
	ctx := request.Context()

	stop := context.AfterFunc(ctx, func() { _ = request.Body.Close() })
	defer stop()
	defer func() { _ = request.Body.Close() }()

	started := time.Now()
	data, err := io.ReadAll(request.Body)
	u.received, u.elapsed = string(data), time.Since(started)

	if err != nil {
		return nil, errors.Join(err, context.Cause(ctx))
	}

	// The response arrives within one timeout of the final byte.
	select {
	case <-time.After(3 * uploadTimeout / 4):
		return httptest.NewRecorder().Result(), nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for upload response: %w", context.Cause(ctx))
	}
}

func writeUpload(ctx context.Context, writer *io.PipeWriter, delay time.Duration) {
	defer func() { _ = writer.Close() }()

	ticks := time.NewTicker(delay)
	defer ticks.Stop()

	for index := range len(uploadContent) {
		if index > 0 {
			select {
			case <-ticks.C:
			case <-ctx.Done():
				return
			}
		}

		_, err := io.WriteString(writer, uploadContent[index:index+1])
		if err != nil {
			return
		}
	}
}

func TestRequestWithBodyIsNeverRepeated(t *testing.T) {
	t.Parallel()

	var calls int

	transport := uploadTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		_ = request.Body.Close()

		return nil, io.ErrUnexpectedEOF
	})
	client := &Client{url: testAddress, through: transport, timeout: time.Second, size: maxAnswer}

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, client.URL(), strings.NewReader("body"),
	)
	if err != nil {
		panic(err)
	}

	response, err := client.Do(request)
	if err == nil {
		defer func() { _ = response.Body.Close() }()
	}

	if !errors.Is(err, io.ErrUnexpectedEOF) || calls != 1 {
		t.Errorf("%d sends, error %v", calls, err)
	}
}
