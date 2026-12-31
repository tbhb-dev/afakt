// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

const (
	polled = "sha256:polled"
	hold   = 2 * time.Second
)

// slowImages are images whose pull takes as long as the test says. It counts the pulls.
type slowImages struct {
	*pulls

	started int
	ended   int
	end     chan error
}

func (s *slowImages) Fetch(
	ctx context.Context, _ app.ImageToken, _, reference, _ string, watch func(func() int64),
) (workloads.SignedImage, error) {
	s.started++
	defer func() { s.ended++ }()

	watch(func() int64 { return 42 })

	var image workloads.SignedImage

	select {
	case <-ctx.Done():
		return image, ctx.Err()
	case err := <-s.end:
		if err != nil {
			return image, err
		}
	}

	image.Digest = reference
	image.Parts = []workloads.ImageFile{{Digest: reference, Size: 7}}

	return image, nil
}

func slow() (*slowImages, *app.SignedImages) {
	held := &slowImages{pulls: newPulls(func() {}), started: 0, ended: 0, end: make(chan error)}
	pull := app.Pull{Cache: held.pulls, Images: held, Unsupported: nil}
	images := pull.Signed(held.vault, slog.New(slog.DiscardHandler), "p1", "CACHE")

	if images == nil {
		panic("no pulls")
	}

	return held, images
}

// Safety and liveness: callers that ask for one image share one pull, which goes on after
// they leave. A poll answers within its hold with how far the pull is, and the one after its
// end gets the files. The next poll pulls again, so that the signature is checked anew.
func TestPollShares(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		held, images := slow()
		defer images.Close()

		checkRunning(t, held, images)

		go func() { held.end <- nil }()

		got, err := images.Poll(t.Context(), polled, amd64, hold)
		if err != nil || !got.Done || len(got.Files) != 1 || got.Files[0].Size != 7 {
			t.Fatalf("after the pull: %+v, %v", got, err)
		}

		go func() { held.end <- nil }()

		_, err = images.Poll(t.Context(), polled, amd64, hold)
		if err != nil || held.started != 2 {
			t.Fatalf("the next poll: %d pulls, %v", held.started, err)
		}
	})
}

// checkRunning has one caller leave a pull and another one ask how far it is.
func checkRunning(t *testing.T, held *slowImages, images *app.SignedImages) {
	t.Helper()

	left, cancel := context.WithCancel(t.Context())

	go func() {
		time.Sleep(time.Second)
		cancel()
	}()

	_, err := images.Poll(left, polled, amd64, hold)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the caller that left got %v", err)
	}

	got, err := images.Poll(t.Context(), polled, amd64, hold)
	if err != nil || got.Done || got.Progress != 42 || got.Files != nil {
		t.Fatalf("while the pull runs: %+v, %v", got, err)
	}

	if held.started != 1 || held.ended != 0 {
		t.Fatalf("%d pulls, %d ended", held.started, held.ended)
	}
}

// Safety: a failed pull answers one caller, and the next one pulls again. A result that
// nobody asked for in time doesn't count, because its signature check is old.
func TestPollForgets(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		held, images := slow()
		defer images.Close()

		refused := &workloads.ImageError{Kind: workloads.ErrImageRefused, Reason: ""}

		go func() { held.end <- refused }()

		_, err := images.Poll(t.Context(), polled, amd64, hold)
		if !errors.Is(err, workloads.ErrImageRefused) {
			t.Fatalf("a refused pull: %v", err)
		}

		// This one ends while nobody waits, and then gets old.
		got, err := images.Poll(t.Context(), polled, amd64, hold)
		if err != nil || got.Done || held.started != 2 {
			t.Fatalf("after a failed pull: %+v, %v, %d pulls", got, err, held.started)
		}

		held.end <- refused

		time.Sleep(time.Minute)

		go func() { held.end <- nil }()

		got, err = images.Poll(t.Context(), polled, amd64, hold)
		if err != nil || !got.Done || held.started != 3 {
			t.Fatalf("after an old result: %+v, %v, %d pulls", got, err, held.started)
		}
	})
}

// Liveness: a finished pull that nobody comes back for goes when somebody asks for another
// image, and the caller of that image later pulls again.
func TestPollExpires(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		held, images := slow()
		defer images.Close()

		_, err := images.Poll(t.Context(), polled, amd64, hold)
		if err != nil {
			t.Fatal(err)
		}

		held.end <- nil

		time.Sleep(time.Minute)

		for range 2 {
			_, err = images.Poll(t.Context(), "sha256:other", amd64, hold)
			if err != nil {
				t.Fatal(err)
			}
		}

		if waiting := images.Waiting(); waiting != 1 {
			t.Errorf("%d pulls are kept", waiting)
		}
	})
}

// Liveness: Close ends each pull and waits for it, and nothing starts after it.
func TestPollClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		held, images := slow()

		_, err := images.Poll(t.Context(), polled, amd64, hold)
		if err != nil {
			t.Fatal(err)
		}

		images.Close()

		if held.ended != 1 {
			t.Fatalf("%d pulls ended", held.ended)
		}

		_, err = images.Poll(t.Context(), polled, amd64, hold)
		if !errors.Is(err, context.Canceled) || held.started != 1 {
			t.Fatalf("after the end: %v, %d pulls", err, held.started)
		}
	})
}
