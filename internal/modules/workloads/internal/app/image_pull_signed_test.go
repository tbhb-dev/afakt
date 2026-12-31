// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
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
	context.Context, app.ImageToken, string, string, string, func(func() int64),
) (workloads.SignedImage, error) {
	end := make(chan ending)
	h.started <- end

	got := <-end

	var image workloads.SignedImage

	// Like the real images, a failure gives no digest.
	if got.err != nil {
		return image, &workloads.ImageError{Kind: got.err, Reason: ""}
	}

	image.Digest = got.digest
	for _, file := range imageFiles()[got.digest] {
		image.Parts = append(image.Parts, workloads.ImageFile{Digest: file, Size: 1})
	}

	return image, nil
}

type pendingPull struct {
	reference string
	cancel    context.CancelFunc
	end       chan ending
	done      chan error
}

// startPull returns once the pull waits in the download.
func startPull(
	ctx context.Context, images *app.SignedImages, held heldImages, reference string,
) pendingPull {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)

	go func() {
		_, err := images.Fetch(ctx, reference, amd64, ignore)
		done <- err
	}()

	return pendingPull{reference, cancel, <-held.started, done}
}

// opens says whether part opens for image, and fails on any other answer than "no such
// image".
func opens(test rapid.TB, images *app.SignedImages, image, part string) bool {
	test.Helper()

	file, err := images.Open(image, part)
	if err == nil {
		got, readErr := io.ReadAll(file)
		if readErr == nil && string(got) == "CACHE "+part {
			return true
		}

		test.Fatalf("open %s: %q, %v", part, got, readErr)
	}

	if !errors.Is(err, workloads.ErrImageNotFound) || err.Error() != "image-not-found" {
		test.Fatalf("open %s: %v", part, err)
	}

	return false
}

// A file opens only for an image whose last check of the signature was good and that names it,
// whatever the order in which pulls start and end. So a refused digest leaves the list, also
// when the caller has left, and a file of another image never opens.
func TestSignedImages(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		held := heldImages{newPulls(nil), make(chan chan ending)}
		images := held.signedFor(held)
		good := map[string]bool{} // The model: the images whose last check was good.

		var pending []pendingPull

		run.Repeat(map[string]func(*rapid.T){
			"start": func(run *rapid.T) {
				references := []string{"latest", imageA, imageB, imageC}
				reference := rapid.SampledFrom(references).Draw(run, "reference")
				pending = append(pending, startPull(t.Context(), images, held, reference))
			},
			endStep: func(run *rapid.T) {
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

		for _, pull := range pending {
			endPull(run, pull, good)
		}
	})
}

// checkOpen expects each good image to open its own files, and no other one.
func checkOpen(run *rapid.T, images *app.SignedImages, good map[string]bool) {
	for image, files := range imageFiles() {
		parts := []string{imageA, imageB, imageC, sharedFile, "own-a", "own-b", otherName}
		for _, part := range parts {
			want := good[image] && slices.Contains(files, part)
			if opens(run, images, image, part) != want {
				run.Fatalf("%s opens for %s: %t, with %v", part, image, !want, good)
			}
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
		nil, workloads.ErrImageUnsigned, workloads.ErrImagePull,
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
	case errors.Is(how.err, workloads.ErrImageUnsigned):
		delete(good, pull.reference) // A tag is no key, so it removes nothing.
	}
}
