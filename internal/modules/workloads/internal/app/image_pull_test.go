// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

const madeUpValue = "made-up-token-"

// vault stands for the module of secrets. It counts the audit entries of its grants.
type vault struct {
	entries []string
	err     error
}

func (v *vault) GrantImagePull(_ context.Context, project string) (app.ImageToken, error) {
	if v.err != nil {
		var none app.ImageToken

		return none, v.err
	}

	v.entries = append(v.entries, project)

	return app.NewImageToken([]byte(madeUpValue + "a")), nil
}

// pulls notes what a pull does, in order. It stands for the cache and the images.
type pulls struct {
	*vault

	output                     *strings.Builder
	steps                      []string
	useErr, fetchErr, cleanErr error
	during                     func()
}

func newPulls(during func()) *pulls {
	return &pulls{
		vault: &vault{nil, nil}, output: new(strings.Builder), steps: nil,
		useErr: nil, fetchErr: nil, cleanErr: nil, during: during,
	}
}

const signedDigest = "signed"

func (p *pulls) Use(_ context.Context, dir string) (func(), error) {
	p.note("use " + dir)

	return func() { p.note("release") }, p.useErr
}

func (p *pulls) Clean(dir string) error {
	p.note("clean " + dir)

	return p.cleanErr
}

func (p *pulls) Fetch(
	_ context.Context, pull app.ImageToken, cache, reference, _ string,
	_ func(func() int64),
) (workloads.SignedImage, error) {
	p.note(fmt.Sprintf("fetch %s to %s with %s, %s", reference, cache, pull, pull.Reveal()))
	p.during()

	var image workloads.SignedImage

	if p.fetchErr != nil {
		return image, p.fetchErr
	}

	image.Digest = signedDigest
	image.Parts = []workloads.ImageFile{{Digest: signedDigest, Size: 1}}

	return image, nil
}

// Open gives a file with the folder and the part that it was asked for.
func (p *pulls) Open(cache, part string) (io.ReadSeekCloser, error) {
	return named{strings.NewReader(cache + " " + part)}, nil
}

func (*pulls) Processors(context.Context, app.ImageToken, string, string) ([]string, error) {
	return []string{amd64}, nil
}

func (*pulls) Cached(context.Context, string, string) []string { return nil }

// named is a file in memory.
type named struct{ *strings.Reader }

func (named) Close() error { return nil }

func (p *pulls) signed() *app.SignedImages { return p.signedFor(p) }

// signedFor returns the pulls of a server that can pull, with these images.
func (p *pulls) signedFor(images app.Images) *app.SignedImages {
	pull := app.Pull{Cache: p, Images: images, Unsupported: nil}

	signed := pull.Signed(p.vault, slog.New(slog.NewTextHandler(p.output, nil)), "p1", "CACHE")
	if signed == nil {
		panic("no pulls") // nilaway doesn't know that t.Fatal ends the test.
	}

	return signed
}

func (p *pulls) pull(ctx context.Context) (string, error) {
	image, err := p.signed().Fetch(ctx, "latest", amd64, ignore)

	return image.Digest, err
}

const amd64 = "amd64"

// ignore takes no look at how far a pull is.
func ignore(func() int64) {}

func (p *pulls) note(step string) {
	p.steps = append(p.steps, fmt.Sprintf("%d %s", len(p.entries), step))
}

// The grant, with its audit entry, comes before the cache's lock, and the lock lasts until the
// download is over. The end of the caller wins over a failure, but not over a digest. Only a
// pull that worked cleans the cache, after the lock and before it returns, and a failed cleanup
// only warns.
func TestPullRoute(t *testing.T) {
	t.Parallel()

	refused := &workloads.ImageError{Kind: workloads.ErrImageRefused, Reason: ""}
	failed := []string{
		"1 use CACHE", "1 fetch latest to CACHE with [secret], " + madeUpValue + "a", "1 release",
	}
	all := append(slices.Clone(failed), "1 clean CACHE")

	for name, test := range map[string]struct {
		ends                             bool
		useErr, fetchErr, cleanErr, want error
		steps                            []string
	}{
		"works":         {false, nil, nil, nil, nil, all},
		"ends late":     {true, nil, nil, nil, nil, all},
		"cleanup fails": {false, nil, nil, errDown, nil, all},
		"fails":         {false, nil, refused, nil, refused, failed},
		"ends":          {true, nil, refused, nil, context.Canceled, failed},
		"no cache":      {false, refused, nil, nil, refused, failed[:1]},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		fake := newPulls(func() {
			if test.ends {
				cancel()
			}
		})
		fake.useErr, fake.fetchErr, fake.cleanErr = test.useErr, test.fetchErr, test.cleanErr

		digest, err := fake.pull(ctx)

		cancel()

		if (digest == signedDigest) != (test.want == nil) || !errors.Is(err, test.want) ||
			!slices.Equal(fake.steps, test.steps) {
			t.Errorf("%s: %q, %v, %q", name, digest, err, fake.steps)
		}

		warned := strings.Contains(fake.output.String(), "image cache not cleaned")
		if warned != (test.cleanErr != nil) {
			t.Errorf("%s: warned %t: %s", name, warned, fake.output)
		}
	}
}

// Each request on the same route takes a grant of its own, and it's there before the lock.
func TestPullRouteAgain(t *testing.T) {
	t.Parallel()

	fake := newPulls(func() {})
	route := fake.signed()

	_, first := route.Fetch(t.Context(), "latest", amd64, ignore)
	_, second := route.Fetch(t.Context(), "latest", amd64, ignore)

	entries := make([]string, len(fake.steps))
	for i, step := range fake.steps {
		entries[i], _, _ = strings.Cut(step, " ")
	}

	if errors.Join(first, second) != nil ||
		!slices.Equal(entries, []string{"1", "1", "1", "1", "2", "2", "2", "2"}) {
		t.Errorf("%v, %v, %q", first, second, fake.steps)
	}
}

func TestPullRouteRefuses(t *testing.T) {
	t.Parallel()

	fake := newPulls(func() {})
	fake.err = workloads.ErrNoImageToken

	digest, err := fake.pull(t.Context())
	if digest != "" || !errors.Is(err, workloads.ErrNoImageToken) || fake.steps != nil {
		t.Errorf("no token: %q, %v, %q", digest, err, fake.steps)
	}

	var here app.Pull

	elsewhere := here
	elsewhere.Unsupported = errDown

	if here.Signed(nil, nil, "p1", "") != nil || elsewhere.Signed(nil, nil, "p1", "CACHE") != nil {
		t.Error("pulls without a cache, or without local workloads")
	}
}

func TestImageTokenRedacts(t *testing.T) {
	t.Parallel()

	var empty app.ImageToken
	if empty.Reveal() != nil {
		t.Fatalf("empty reveal: %q", empty.Reveal())
	}

	tok := app.NewImageToken([]byte(madeUpValue + "b"))

	text, err := tok.MarshalText()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	if got := fmt.Sprintf(
		"%s %v %#v %s %s", tok, tok, tok, tok.String(), text,
	); got != "[secret] [secret] [secret] [secret] [secret]" {
		t.Errorf("formatted as %q", got)
	}

	if got := tok.LogValue().String(); got != "[secret]" {
		t.Errorf("log value %q", got)
	}

	raw := tok.Reveal()
	if string(raw) != madeUpValue+"b" {
		t.Errorf("reveal got %q", raw)
	}

	if len(raw) > 0 {
		raw[0] = 'X'
	}

	if got := string(tok.Reveal()); got != madeUpValue+"b" {
		t.Errorf("reveal was not copied: %q", got)
	}
}
