// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	imageA, imageB, imageC = "sha256:a", "sha256:b", "sha256:c"
	sharedFile             = "shared"
)

// imageFiles are the files of each image. Two of them share one.
func imageFiles() map[string][]string {
	return map[string][]string{
		imageA: {imageA, sharedFile, "own-a"},
		imageB: {imageB, sharedFile, "own-b"},
		imageC: {imageC},
	}
}

// ending says how a pull ends. Without an error, the image has a good signature.
type ending struct {
	digest string
	err    error
}

// heldImages are images whose pulls each wait for the test to end them.
type heldImages struct {
	*pulls

	started chan chan ending
}

func (h heldImages) Fetch(
	context.Context, port.SecretValue, string, string,
) (workload.SignedImage, error) {
	end := make(chan ending)
	h.started <- end

	got := <-end

	return workload.SignedImage{Digest: got.digest, Parts: imageFiles()[got.digest]}, got.err
}

type pendingPull struct {
	reference string
	cancel    context.CancelFunc
	end       chan ending
	done      chan error
}

// startPull returns once the pull waits in the download.
func startPull(
	ctx context.Context, images *secrets.SignedImages, held heldImages, reference string,
) pendingPull {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)

	go func() {
		_, err := images.Fetch(ctx, reference)
		done <- err
	}()

	return pendingPull{reference, cancel, <-held.started, done}
}

// opens says whether part opens, and fails on any other answer than "no such image".
func opens(test rapid.TB, images *secrets.SignedImages, part string) bool {
	test.Helper()

	file, err := images.Open(part)
	if err == nil && file.MediaType == "CACHE "+part {
		return true
	}

	if !errors.Is(err, workload.ErrImageNotFound) || err.Error() != "image-not-found" {
		test.Fatalf("open %s: %q, %v", part, file.MediaType, err)
	}

	return false
}

// Only the files of an image whose last check of the signature was good open, whatever the order
// in which pulls start and end. So a refused digest leaves the list, also when the caller has
// left, and a file that another image on the list has stays.
func TestSignedImages(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		fix, _ := newImageFixture(imageToken("a", 1))
		held := heldImages{&pulls{fix, nil, nil, nil, nil, nil}, make(chan chan ending)}
		images := held.signedFor(held)
		good := map[string]bool{} // The model: the images whose last check was good.

		var pending []pendingPull

		defer func() {
			for _, pull := range pending {
				pull.cancel()

				pull.end <- ending{"", errDown}

				err := <-pull.done
				if !errors.Is(err, context.Canceled) {
					t.Errorf("a pull that nobody ended: %v", err)
				}
			}
		}()

		run.Repeat(map[string]func(*rapid.T){
			"start": func(run *rapid.T) {
				references := []string{"latest", imageA, imageB, imageC}
				reference := rapid.SampledFrom(references).Draw(run, "reference")
				pending = append(pending, startPull(t.Context(), images, held, reference))
			},
			"end": func(run *rapid.T) {
				if len(pending) == 0 {
					run.Skip("no pull")
				}

				at := rapid.IntRange(0, len(pending)-1).Draw(run, "pull")
				pull := pending[at]
				pending = slices.Delete(pending, at, at+1)

				endPull(run, pull, good)
			},
			"": func(run *rapid.T) { checkOpen(run, images, good) },
		})
	})
}

// checkOpen expects the files of the good images to open, and no other one.
func checkOpen(run *rapid.T, images *secrets.SignedImages, good map[string]bool) {
	for _, part := range []string{
		imageA, imageB, imageC, sharedFile, "own-a", "own-b", "unknown",
	} {
		want := false
		for digest, files := range imageFiles() {
			want = want || good[digest] && slices.Contains(files, part)
		}

		if opens(run, images, part) != want {
			run.Fatalf("%s opens: %t, with %v", part, !want, good)
		}
	}
}

// endPull ends a pull in a drawn way, and brings the model up to date.
func endPull(run *rapid.T, pull pendingPull, good map[string]bool) {
	how := ending{pull.reference, nil}
	if pull.reference == "latest" {
		how.digest = rapid.SampledFrom([]string{imageA, imageB}).Draw(run, "names")
	}

	how.err = rapid.SampledFrom([]error{
		nil, workload.ErrImageUnsigned, workload.ErrImagePull,
	}).Draw(run, "outcome")
	want := how.err

	if rapid.Bool().Draw(run, "caller leaves") {
		pull.cancel()

		if want != nil {
			want = context.Canceled
		}
	}

	pull.end <- how

	err := <-pull.done
	if !errors.Is(err, want) || (err == nil) != (want == nil) {
		run.Fatalf("pull of %s: %v, want %v", pull.reference, err, want)
	}

	switch {
	case how.err == nil:
		good[how.digest] = true
	case errors.Is(how.err, workload.ErrImageUnsigned):
		delete(good, pull.reference) // A tag is no key, so it removes nothing.
	}
}
