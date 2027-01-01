// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// patchStand is the folder of one instance that has ended, and the server that
// gets its patch and its end.
type patchStand struct {
	noFolders
	Ends

	kept     workloads.KeptPatch
	answer   error // The server's answer to the patch.
	messages []string
}

func (s *patchStand) Patch(context.Context, workloads.Folder) (workloads.KeptPatch, error) {
	return s.kept, nil
}

func (s *patchStand) Answered(_ context.Context, _ workloads.Folder, answer string) error {
	s.messages = append(s.messages, answer)

	return nil
}

func (s *patchStand) StorePatch(
	_ context.Context, upload workloads.PatchUpload, body io.Reader,
) error {
	data, err := io.ReadAll(body)
	s.messages = append(s.messages, upload.Digest+" "+string(data))

	if err != nil {
		return errors.Join(err)
	}

	return s.answer
}

func (s *patchStand) End(_ context.Context, report workloads.EndReport) error {
	s.messages = append(s.messages, sentEnd+" "+string(report.PatchFailure))

	return nil
}

// try is one turn of a worker for the instance.
func (s *patchStand) try(t *testing.T) []string {
	t.Helper()

	loop := new(delivery)
	loop.Folders, loop.Ends, loop.log = s, s, slog.New(slog.DiscardHandler)
	instance := folder(0)
	instance.Gone = true
	s.messages = nil

	var claim workloads.Claim

	loop.send(t.Context(), claim, instance)
	loop.work.wait()

	return s.messages
}

// The patch goes before the end, and an end that the server can't have yet waits.
func TestSendPatch(t *testing.T) {
	t.Parallel()

	whole := workloads.KeptPatch{Data: []byte("diff"), Digest: "d"}
	refused := workloads.RefusalError{Answer: "NotFound"}
	ended, answered, sent := sentEnd+" ", domain.EndedAnswer, "d diff"
	missing := ended + string(workloads.PatchMissing)

	for _, test := range []struct {
		name   string
		kept   workloads.KeptPatch
		answer error
		want   []string
	}{
		{"whole", whole, nil, []string{sent, ended, answered}},
		{"outage", whole, errAway, []string{sent}},
		{"store full", whole, workloads.ErrContentStoreFull, []string{sent}},
		{"refused", whole, workloads.ErrPatchRefused, []string{sent, missing, answered}},
		{"conflict", whole, workloads.ErrPatchConflict, []string{sent, missing, answered}},
		{"instance refused", whole, refused, []string{sent, refused.Answer}},
		{"no record", workloads.KeptPatch{}, nil, []string{ended, answered}},
		{
			"failure",
			workloads.KeptPatch{Failure: workloads.PatchTooLarge},
			nil,
			[]string{ended + string(workloads.PatchTooLarge), answered},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			stand := &patchStand{
				Taking: nil, Ends: nil,
				kept: test.kept, answer: test.answer, messages: nil,
			}

			if got := stand.try(t); !slices.Equal(got, test.want) {
				t.Errorf("messages = %q, want %q", got, test.want)
			}

			if len(test.want) > 1 { // Only an end that waits has the patch alone.
				return
			}

			// The server is back, and another run of the worker gets to the folder.
			stand.answer = nil

			want := []string{sent, ended, answered}
			if got := stand.try(t); !slices.Equal(got, want) {
				t.Errorf("messages after the wait = %q, want %q", got, want)
			}
		})
	}
}
