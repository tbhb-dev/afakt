// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// deployment is the ID of the database in these tests.
const deployment = "deployment"

// counted records how many writes began, which every refusal has to avoid.
type counted struct {
	app.Store

	began, completed int
}

func (*counted) DeploymentID(context.Context) (string, error) { return deployment, nil }

func (c *counted) BeginContent(context.Context, workloads.Content) error {
	c.began++

	return nil
}

func (c *counted) CompleteContent(context.Context, string, string, time.Time) error {
	c.completed++

	return nil
}

// same keeps the last object, which is enough for one upload at a time.
type same struct {
	app.ContentStore

	data []byte
}

func (s *same) Put(_ context.Context, _ string, data []byte) (string, error) {
	s.data = bytes.Clone(data)

	return fakeNUID, nil
}

func (s *same) Get(context.Context, string, string, int64) ([]byte, error) { return s.data, nil }

func newService() (*app.ContentService, *counted) {
	records := &counted{nil, 0, 0}
	d := app.Deps{Store: records, Content: &same{nil, nil}}

	return app.NewContentService(d, "project", time.Now), records
}

// A wrong length, a wrong digest and too many bytes are refused before anything
// is recorded.
func TestStoreInputRefuses(t *testing.T) {
	t.Parallel()

	input := []byte("input")
	digest := domain.Digest(input)
	large := make([]byte, domain.MaxInputSize+1)

	for name, row := range map[string]struct {
		size   int64
		digest string
		body   io.Reader
		want   error
	}{
		"short body": {6, digest, bytes.NewReader(input), workloads.ErrContentSize},
		"long body":  {4, digest, bytes.NewReader(input), workloads.ErrContentSize},
		"broken body": {
			5, digest, iotest.TimeoutReader(strings.NewReader("input")),
			workloads.ErrContentSize,
		},
		"other digest": {5, domain.Digest(nil), bytes.NewReader(input), workloads.ErrContentDigest},
		"large size": {
			domain.MaxInputSize + 1, digest, bytes.NewReader(input), workloads.ErrContentTooLarge,
		},
		"large body": {
			domain.MaxInputSize, domain.Digest(large), bytes.NewReader(large),
			workloads.ErrContentTooLarge,
		},
	} {
		service, records := newService()

		ref, err := service.StoreInput(t.Context(), row.size, row.digest, row.body)
		if !errors.Is(err, row.want) || ref.ID != "" || records.began != 0 {
			t.Errorf(
				"%s: got %+v, %v and %d records, want %v",
				name,
				ref,
				err,
				records.began,
				row.want,
			)
		}
	}

	service, records := newService()
	full := large[:domain.MaxInputSize]

	ref, err := service.StoreInput(t.Context(), int64(len(full)), domain.Digest(full),
		bytes.NewReader(full))
	if err != nil || ref.Size != domain.MaxInputSize || records.completed != 1 {
		t.Errorf("the largest input: got %+v, %v", ref, err)
	}
}

// Another write than the four that run is refused, and one that ends makes room.
func TestStoreInputTakesFourAtOnce(t *testing.T) {
	t.Parallel()

	service, _ := newService()
	digest := domain.Digest(nil)

	writers := make([]*io.PipeWriter, 0, domain.MaxInputWrites)

	done := make(chan error)

	for range domain.MaxInputWrites {
		reader, writer := io.Pipe()
		writers = append(writers, writer)

		go func() {
			_, err := service.StoreInput(t.Context(), 1, digest, reader)
			done <- err
		}()

		// The write returns once the service reads, so it holds its slot.
		_, err := writer.Write([]byte("x"))
		if err != nil {
			t.Fatal(err)
		}
	}

	_, err := service.StoreInput(t.Context(), 0, digest, strings.NewReader(""))
	if !errors.Is(err, workloads.ErrContentBusy) {
		t.Errorf("a fifth write: got %v", err)
	}

	for _, writer := range writers {
		_ = writer.Close()

		// The one byte that came doesn't have the digest.
		err = <-done
		if !errors.Is(err, workloads.ErrContentDigest) {
			t.Errorf("an ended write: got %v", err)
		}
	}

	_, err = service.StoreInput(t.Context(), 0, digest, strings.NewReader(""))
	if err != nil {
		t.Errorf("after they ended: got %v", err)
	}
}

// unfinished is a database that fails to complete a write, and then to discard it.
type unfinished struct{ counted }

var errComplete, errDiscard = errors.New("can't complete"), errors.New("can't discard")

func (*unfinished) CompleteContent(context.Context, string, string, time.Time) error {
	return errComplete
}

func (*unfinished) DiscardContent(context.Context, string, time.Time) error { return errDiscard }

// The caller learns why the write failed, and the log alone why its record
// stays.
func TestFailedDiscardIsLogged(t *testing.T) {
	t.Parallel()

	var logged strings.Builder

	d := app.Deps{Store: &unfinished{counted{nil, 0, 0}}, Content: &same{nil, nil}}
	service := app.NewContentService(d, "project", time.Now)
	stop := service.Start(t.Context(), slog.New(slog.NewTextHandler(&logged, nil)), false)

	defer stop()

	_, err := service.StoreInput(t.Context(), 0, domain.Digest(nil), strings.NewReader(""))
	if !errors.Is(err, errComplete) || errors.Is(err, errDiscard) {
		t.Errorf("got %v", err)
	}

	if !strings.Contains(logged.String(), errDiscard.Error()) ||
		strings.Contains(logged.String(), errComplete.Error()) {
		t.Errorf("log: %s", &logged)
	}
}
