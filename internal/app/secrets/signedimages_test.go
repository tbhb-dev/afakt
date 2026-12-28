// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	imageA, imageB, imageC = "sha256:a", "sha256:b", "sha256:c"
	sharedPart             = "shared"
	partOfA, partOfB       = "only-a", "only-b"
	tagged                 = "latest"
)

// imageParts are the files of each image. Two of them share one.
func imageParts(digest string) []string {
	return map[string][]string{
		imageA: {imageA, sharedPart, partOfA},
		imageB: {imageB, sharedPart, partOfB},
		imageC: {imageC, "only-c"},
	}[digest]
}

// ending says how one pull of heldImages ends. An image without an error has a good signature.
type ending struct {
	digest string
	err    error
}

// heldImages stands for the cache and the registry. Each pull waits for the test to end it.
type heldImages struct{ started chan chan ending }

func (heldImages) Use(context.Context, string) (func(), error) { return func() {}, nil }

func (heldImages) Clean(string) error { return nil }

func (h heldImages) Fetch(
	context.Context, port.SecretValue, string, string,
) (workload.SignedImage, error) {
	end := make(chan ending)
	h.started <- end

	got := <-end

	var image workload.SignedImage

	if got.err != nil {
		return image, got.err
	}

	image.Digest, image.Parts = got.digest, imageParts(got.digest)

	return image, nil
}

// Open gives a file that names the folder and the part.
func (heldImages) Open(cache, part string) (workload.ImagePart, error) {
	file := struct {
		io.ReadSeeker
		io.Closer
	}{strings.NewReader(cache + " " + part), io.NopCloser(nil)}

	return workload.ImagePart{ReadSeekCloser: file, MediaType: ""}, nil
}

type pendingPull struct {
	reference string
	cancel    context.CancelFunc
	end       chan ending
	done      chan error
}

func newSignedImages() (*secrets.SignedImages, heldImages) {
	fix, _ := newImageFixture(imageToken("a", 1))
	held := heldImages{make(chan chan ending)}
	pull := secrets.Pull{Cache: held, Images: held, Unsupported: nil}

	return mustSign(pull, fix.service), held
}

// mustSign returns the pulls of a server that can pull.
func mustSign(pull secrets.Pull, service *secrets.Service) *secrets.SignedImages {
	images := pull.Signed(service, "p1", "CACHE")
	if images == nil {
		panic("no pulls") // nilaway doesn't know that t.Fatal ends the test.
	}

	return images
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

func (p pendingPull) finish(how ending) error {
	p.end <- how

	return <-p.done
}

// opens says whether part can be read, and fails on any other answer than "no such image".
func opens(test rapid.TB, images *secrets.SignedImages, part string) bool {
	test.Helper()

	file, err := images.Open(part)
	if err != nil {
		if !errors.Is(err, workload.ErrImageNotFound) || err.Error() != "image-not-found" ||
			file.ReadSeekCloser != nil {
			test.Fatalf("open %s: %v", part, err)
		}

		return false
	}

	content, err := io.ReadAll(file)
	if err != nil || string(content) != "CACHE "+part {
		test.Fatalf("open %s: %q, %v", part, content, err)
	}

	return true
}

// Only the files of an image whose last check of the signature was good open, whatever the order
// in which pulls start and end.
func TestSignedImages(t *testing.T) {
	t.Parallel()

	digests := []string{imageA, imageB, imageC}
	every := []string{imageA, imageB, imageC, sharedPart, partOfA, partOfB, "only-c", "other"}

	rapid.Check(t, func(run *rapid.T) {
		images, held := newSignedImages()
		good := map[string]bool{} // The model: the images whose last check was good.

		var pending []pendingPull

		defer func() {
			for _, pull := range pending {
				_ = pull.finish(ending{"", errDown})
			}
		}()

		run.Repeat(map[string]func(*rapid.T){
			"start": func(run *rapid.T) {
				references := append([]string{tagged}, digests...)
				reference := rapid.SampledFrom(references).Draw(run, "ref")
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
			"": func(run *rapid.T) {
				for _, part := range every {
					want := slices.ContainsFunc(digests, func(digest string) bool {
						return good[digest] && slices.Contains(imageParts(digest), part)
					})
					if opens(run, images, part) != want {
						run.Fatalf("%s opens: %t, with %v", part, !want, good)
					}
				}
			},
		})
	})
}

// endPull ends a pull in a drawn way, and brings the model up to date.
func endPull(run *rapid.T, pull pendingPull, good map[string]bool) {
	how := ending{pull.reference, nil}
	if pull.reference == tagged {
		how.digest = rapid.SampledFrom([]string{imageA, imageB, imageC}).Draw(run, "names")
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

	err := pull.finish(how)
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

// A refused digest leaves the list, also when the caller has left. A file that another image
// on the list has stays.
func TestRefusedDigestLeavesList(t *testing.T) {
	t.Parallel()

	for _, leaves := range []bool{false, true} {
		images, held := newSignedImages()

		for _, digest := range []string{imageA, imageB} {
			err := startPull(t.Context(), images, held, digest).finish(ending{digest, nil})
			if err != nil {
				t.Fatal(err)
			}
		}

		pull := startPull(t.Context(), images, held, imageA)
		want := error(workload.ErrImageUnsigned)

		if leaves {
			pull.cancel()

			want = context.Canceled
		}

		err := pull.finish(ending{"", workload.ErrImageUnsigned})
		if !errors.Is(err, want) {
			t.Errorf("caller left %t: %v, want %v", leaves, err, want)
		}

		for part, open := range map[string]bool{
			imageA: false, partOfA: false, sharedPart: true, imageB: true, partOfB: true,
		} {
			if opens(t, images, part) != open {
				t.Errorf("caller left %t: %s opens: %t", leaves, part, !open)
			}
		}
	}
}
