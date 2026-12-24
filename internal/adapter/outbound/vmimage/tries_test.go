// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/support/faults"
)

// An answer is what a registry does with one request. A number is a status.
const (
	good   = "good"
	silent = "silent"
	broken = "broken" // The connection breaks before an answer.
	cut    = "cut"    // It breaks after some bytes.
	denied = "403"
	busy   = "503"

	someBytes = 3
)

// recorder keeps the state, fault, subject, and tries of each report.
type recorder []string

func (r *recorder) Report(_ context.Context, report faults.Report) {
	line := fmt.Sprintf("%s %s %s %d", report.State, report.Fault, report.Subject, report.Tries)
	*r = append(*r, line)
}

// scripted answers without a network, so it also works in virtual time.
type scripted struct {
	registry http.Handler
	next     func(*http.Request) string
}

func (s scripted) RoundTrip(req *http.Request) (*http.Response, error) {
	answer, out := s.next(req), httptest.NewRecorder()

	switch answer {
	case silent:
		<-req.Context().Done()

		return nil, req.Context().Err() //nolint:wrapcheck // As a transport does.
	case broken:
		return nil, io.ErrUnexpectedEOF
	case good, cut:
		s.registry.ServeHTTP(out, req)
	default:
		status, _ := strconv.Atoi(answer)
		out.WriteHeader(status)
	}

	response := out.Result()
	response.Request = req

	if answer == cut {
		some := io.LimitReader(response.Body, someBytes)
		response.Body = io.NopCloser(io.MultiReader(some, iotest.ErrReader(io.ErrUnexpectedEOF)))
	}

	return response, nil
}

// Only what can end by itself gets more tries, a fault, and reports. The limits
// are the ones that a person has.
func TestRegistryFails(t *testing.T) {
	t.Parallel()

	for answer, tries := range map[string]int{busy: 3, "429": 3, silent: 3, denied: 1, "404": 1} {
		fix := newImageFixture(t)
		subject := "image-registry-unreachable " + fix.registry.Host()

		synctest.Test(t, func(t *testing.T) {
			var reports recorder

			asked, start := 0, time.Now()
			fix.fetcher.Reporter = &reports
			fix.fetcher.Transport = scripted{fix.registry, func(*http.Request) string {
				asked++

				return answer
			}}

			err := fix.image(t.Context(), t)
			_, named := faults.Of(err)
			took := time.Since(start)

			// One try has no reports, and three have both.
			want := recorder{"handling " + subject + " 1", "unresolved " + subject + " 3"}[:tries-1]

			if err == nil || named != (tries > 1) || asked != tries ||
				!slices.Equal(reports, want) ||
				answer == silent && (took < 90*time.Second || took > 100*time.Second) {
				t.Errorf("%s: %d tries in %s, reports %q, %v", answer, asked, took, reports, err)
			}
		})
	}
}

// layerScript gives the requests for a layer one of answers each, and then good
// ones. It notes a request that finds fewer bytes than came, or one too many.
type layerScript struct {
	partial, layer  string // The file that keeps the bytes, and the digest.
	answers, served []string
	came, failed    int
	wrong           string
	reports         recorder
	err             error
}

// check looks at what the request found.
func (l *layerScript) check(asked string) {
	kept, _ := os.ReadFile(l.partial)
	if len(kept) != l.came || asked != "" && asked != fmt.Sprintf("bytes=%d-23", l.came) ||
		slices.Contains(l.served, denied) || l.failed == 3 {
		l.wrong = fmt.Sprintf("%d of %d bytes are there, range %q", len(kept), l.came, asked)
	}
}

func (l *layerScript) next(req *http.Request) string {
	if !strings.HasSuffix(req.URL.Path, l.layer) {
		return good
	}

	asked, answer := req.Header.Get("Range"), l.answers[0]
	l.answers = l.answers[1:]
	l.check(asked)

	switch {
	case answer == cut && asked == "" && l.came > 0:
		answer = good // It only shows that there are ranges.
	case answer == cut:
		l.came += someBytes
	case asked != "" && (answer == denied || answer == busy):
		answer = broken // After a status, the download may start again.
	}

	l.served = append(l.served, answer)
	l.failed += map[string]int{silent: 1, broken: 1, cut: 1, busy: 1}[answer]

	return answer
}

// download fetches an image into an empty cache.
func (fix *imageFixture) download(t *testing.T, answers []string) *layerScript {
	t.Helper()

	script := new(layerScript)
	script.layer = fix.layer.Digest.Encoded()
	script.answers = slices.Concat(answers, slices.Repeat([]string{good}, 9))

	synctest.Test(t, func(t *testing.T) {
		own := *fix
		own.fetcher.Cache, own.fetcher.Reporter = t.TempDir(), &script.reports
		script.partial = filepath.Join(own.fetcher.Cache, "partial", script.layer)
		own.fetcher.Transport = scripted{fix.registry, script.next}
		script.err = own.image(t.Context(), t)
	})

	return script
}

// A download goes on where the last try stopped, also if the registry was silent
// when it was asked for the rest.
func TestDownloadGoesOn(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	slow := " image-download-slow " + fix.registry.Host()

	for answers, want := range map[string]recorder{
		"cut,good,good":            {"handling" + slow + " 1", "ended" + slow + " 2"},
		"cut,good,silent,good,cut": {"handling" + slow + " 1", "unresolved" + slow + " 3"},
	} {
		got := fix.download(t, strings.Split(answers, ","))
		if got.wrong != "" || strings.Join(got.served, ",") != answers ||
			!slices.Equal(got.reports, want) {
			t.Errorf("%s: %+v", answers, got)
		}
	}
}

// Whatever the registry does, a download fails with a fault after three tries
// and not before, ends at a refusal without one, and never loses a byte.
func TestDownloadAnySequence(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	answers := rapid.SampledFrom([]string{good, silent, broken, cut, busy, denied})

	rapid.Check(t, func(run *rapid.T) {
		got := fix.download(t, rapid.SliceOfN(answers, 0, 8).Draw(run, "answers"))
		_, named := faults.Of(got.err)
		worked := got.failed < 3 && !slices.Contains(got.served, denied)

		if got.wrong != "" || named != (got.failed == 3) || (got.err == nil) != worked {
			run.Fatalf("answers %v, wrong %q, error %v", got.served, got.wrong, got.err)
		}
	})
}

// Only a damaged part in the cache counts as damage, and it has ended only once
// a new download worked.
func TestSavedDamage(t *testing.T) {
	t.Parallel()

	for answer, last := range map[string]string{denied: "unresolved", good: "ended"} {
		var reports recorder

		fix := newImageFixture(t)
		entry := filepath.Join(fix.fetcher.Cache, "blobs", fix.layer.Digest.Encoded())

		err := errors.Join(fix.image(t.Context(), t), os.Remove(entry),
			os.WriteFile(entry, []byte("damaged"), 0o600))
		if err != nil {
			t.Fatal(err)
		}

		// By digest, afakt asks the registry only for the damaged part.
		fix.reference = fix.registry.Host() + "/" + imageRepo + "@" + fix.manifest.Digest.String()
		fix.fetcher.Reporter = &reports
		fix.fetcher.Transport = scripted{fix.registry, func(*http.Request) string { return answer }}
		err = fix.image(t.Context(), t)
		_, named := faults.Of(err)

		subject := " cached-image-damaged " + fix.layer.Digest.String() + " 1"
		if named || (err == nil) != (answer == good) ||
			!slices.Equal(reports, recorder{"handling" + subject, last + subject}) {
			t.Errorf("%s: reports %q, %v", answer, reports, err)
		}
	}
}

// A folder in the way of a good part is neither damage nor a fault.
func TestDestinationInTheWay(t *testing.T) {
	t.Parallel()

	var reports recorder

	fix, layout := newImageFixture(t), t.TempDir()
	fix.fetcher.Reporter = &reports

	err := errors.Join(fix.image(t.Context(), t),
		os.MkdirAll(filepath.Join(layout, "blobs/sha256", fix.layer.Digest.Encoded(), "x"), 0o700))
	if err != nil {
		t.Fatal(err)
	}

	_, err = fix.fetcher.Image(t.Context(), fix.reference, imageArch, layout)
	if _, named := faults.Of(err); err == nil || named || len(reports) != 0 {
		t.Errorf("reports %q, %v", reports, err)
	}
}
