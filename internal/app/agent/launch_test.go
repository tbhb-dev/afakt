// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/agent"
	domain "go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

const projectID, profile = "project_1", "claude-code:primary"

var errOutside = errors.New("no answer")

// outside answers for the profiles and for Temporal, and keeps the starts.
type outside struct {
	state    llmprofile.State
	readErr  error
	startErr error
	hangs    bool // Nothing answers until its caller gives up, or almost.
	started  []domain.Launch
	result   *domain.Result // What the worker reported, if anything.
}

func (o *outside) Get(
	ctx context.Context, project string, key llmprofile.Lookup,
) (llmprofile.View, error) {
	if o.hangs {
		time.Sleep(llmprofile.LoadLimit - time.Second) // A person answers just in time.
	}

	if project != projectID || key.Ref.String() != profile || ctx.Err() != nil {
		return llmprofile.View{}, llmprofile.ErrNotFound
	}

	var view llmprofile.View

	view.State = o.state

	return view, o.readErr
}

func (o *outside) Start(ctx context.Context, asked domain.Launch) error {
	o.started = append(o.started, asked)

	if o.hangs {
		<-ctx.Done()

		return errors.Join(ctx.Err())
	}

	return o.startErr
}

func (o *outside) Result(ctx context.Context, _ string) (domain.Result, error) {
	if o.hangs {
		<-ctx.Done()

		return domain.Result{}, domain.ErrLaunchPending
	}

	if o.result == nil {
		return domain.Result{}, o.readErr
	}

	return *o.result, nil
}

func asked() domain.Launch {
	return domain.Launch{
		LaunchID: "", Worker: "alpha", Harness: "claude", LLMProfile: profile,
		ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "Reply", TimeLimitSeconds: 0,
	}
}

func submit(t *testing.T, fake *outside, asked domain.Launch) (string, error) {
	t.Helper()

	service := agent.Service{
		ProjectID:    projectID,
		Profiles:     fake,
		Launches:     fake,
		Repositories: nil,
	}

	launchID, err := service.Submit(t.Context(), asked, "")
	if err != nil {
		return launchID, fmt.Errorf("submit: %w", err)
	}

	return launchID, nil
}

// A launch that can't run never reaches Temporal, and has no ID to look for.
func TestRefusal(t *testing.T) {
	t.Parallel()

	invalid := asked()
	invalid.Prompt = " "

	for _, test := range []struct {
		asked domain.Launch
		state llmprofile.State
		err   error
		want  error
	}{
		{invalid, llmprofile.StateReady, nil, domain.ErrInvalidLaunch},
		{asked(), llmprofile.StateNotLoaded, nil, llmprofile.ErrNotReady},
		{asked(), llmprofile.StateUnavailable, nil, llmprofile.ErrNotReady},
		{asked(), llmprofile.StateNeedsRotation, nil, llmprofile.ErrNotReady},
		{asked(), llmprofile.StateSecretDeleted, nil, llmprofile.ErrNotReady},
		{asked(), "", nil, llmprofile.ErrNotReady},
		{asked(), llmprofile.StateReady, errOutside, errOutside},
	} {
		fake := &outside{test.state, test.err, nil, false, nil, nil}

		launchID, err := submit(t, fake, test.asked)
		if launchID != "" || !errors.Is(err, test.want) || len(fake.started) != 0 {
			t.Errorf("%q: got %q, %v, and %d starts", test.state, launchID, err, len(fake.started))
		}
	}
}

// counted is outside, and counts the lookups of profiles.
type counted struct {
	outside

	reads int
}

func (c *counted) Get(
	ctx context.Context, project string, key llmprofile.Lookup,
) (llmprofile.View, error) {
	c.reads++

	return c.outside.Get(ctx, project, key)
}

// invalidSettings makes one setting each invalid, in the order of the checks.
func invalidSettings() []struct {
	field  string
	change func(*domain.Launch)
} {
	twice := []domain.AllowedCommand{
		{Command: "cat", RefusedOptions: nil},
		{Command: "cat", RefusedOptions: nil},
	}

	return []struct {
		field  string
		change func(*domain.Launch)
	}{
		{"harness", func(l *domain.Launch) { l.Harness = "gemini" }},
		{"llm_profile", func(l *domain.Launch) { l.LLMProfile = codexProfile }},
		{"model", func(l *domain.Launch) { l.Model = "-p" }},
		{"effort", func(l *domain.Launch) { l.Effort = "ultra" }},
		{
			domain.AllowedCommandsField,
			func(l *domain.Launch) { l.HarnessSettings.AllowedCommands = twice },
		},
		{"image_digest", func(l *domain.Launch) { l.ImageDigest = "latest" }},
	}
}

// Liveness: a launch with invalid settings gets the first of them as its answer, before
// anything reads a profile or starts a launch. A list without a tested image, also an
// empty one, is refused in the same way.
func TestSettingsFailBeforeSubmit(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		request, want := asked(), ""

		for _, setting := range invalidSettings() {
			if rapid.Bool().Draw(trial, setting.field) {
				setting.change(&request)
				want = cmp.Or(want, setting.field)
			}
		}

		if want == "" {
			request.HarnessSettings.AllowedCommands = []domain.AllowedCommand{}
			want = domain.AllowedCommandsField
		}

		fake := &counted{
			outside: outside{llmprofile.StateReady, nil, nil, false, nil, nil},
			reads:   0,
		}
		service := agent.Service{
			ProjectID:    projectID,
			Profiles:     fake,
			Launches:     fake,
			Repositories: nil,
		}
		launchID, err := service.Submit(context.Background(), request, "")

		var refused *domain.FieldError

		if !errors.As(err, &refused) || refused.Field != want || launchID != "" ||
			fake.reads != 0 || len(fake.started) != 0 {
			trial.Fatalf("%q, %v, %d reads, %d starts, want %s",
				launchID, err, fake.reads, len(fake.started), want)
		}
	})
}

// The caller needs the ID even if Temporal didn't answer, because the launch may run.
func TestSubmit(t *testing.T) {
	t.Parallel()

	for _, startErr := range []error{nil, errOutside} {
		fake := &outside{llmprofile.StateReady, nil, startErr, false, nil, nil}
		launchID, err := submit(t, fake, asked())

		want := asked()
		want.LaunchID, want.TimeLimitSeconds = launchID, 30*60

		if len(fake.started) != 1 || !reflect.DeepEqual(fake.started[0], want) ||
			want.Validate() != nil || !errors.Is(err, startErr) ||
			errors.Is(err, domain.ErrLaunchUnacknowledged) != (startErr != nil) {
			t.Errorf("with %v: got %q, %v, started %+v", startErr, launchID, err, fake.started)
		}
	}
}

// A slow answer about the profile takes nothing from the time for the start.
func TestLimits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := &outside{llmprofile.StateReady, nil, nil, true, nil, nil}
		began := time.Now()
		launchID, err := submit(t, fake, asked())

		if took := time.Since(
			began,
		); launchID == "" ||
			took != llmprofile.LoadLimit+4*time.Second ||
			!errors.Is(err, domain.ErrLaunchUnacknowledged) {
			t.Errorf("got %q, %v after %v", launchID, err, took)
		}

		began = time.Now()
		_, err = read(t, fake, launchID)

		if took := time.Since(began); took != 2*time.Second ||
			!errors.Is(err, domain.ErrLaunchPending) {
			t.Errorf("the read got %v after %v", err, took)
		}
	})
}

// silent never says anything about a profile.
type silent struct{ outside }

func (*silent) Get(ctx context.Context, _ string, _ llmprofile.Lookup) (llmprofile.View, error) {
	<-ctx.Done()

	return llmprofile.View{}, errors.Join(ctx.Err())
}

// Without an answer about the profile, nothing starts, and there's no ID to look for.
func TestSilentProfile(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		leaves, took time.Duration
		want         error
	}{
		{time.Hour, llmprofile.LoadLimit, context.DeadlineExceeded},
		{time.Second, time.Second, context.Canceled},
	} {
		synctest.Test(t, func(t *testing.T) {
			fake := &silent{outside{"", nil, nil, false, nil, nil}}
			service := agent.Service{
				ProjectID:    projectID,
				Profiles:     fake,
				Launches:     fake,
				Repositories: nil,
			}

			ctx, leave := context.WithCancel(t.Context())
			defer time.AfterFunc(test.leaves, leave).Stop()
			defer leave()

			began := time.Now()
			launchID, err := service.Submit(ctx, asked(), "")

			if took := time.Since(began); launchID != "" || took != test.took ||
				!errors.Is(err, test.want) || len(fake.started) != 0 {
				t.Errorf(
					"got %q, %v after %v, and %d starts",
					launchID,
					err,
					took,
					len(fake.started),
				)
			}
		})
	}
}

func read(t *testing.T, fake *outside, launchID string) (domain.Result, error) {
	t.Helper()

	service := agent.Service{
		ProjectID:    projectID,
		Profiles:     fake,
		Launches:     fake,
		Repositories: nil,
	}

	result, err := service.Result(t.Context(), launchID)
	if err != nil {
		return result, fmt.Errorf("read: %w", err)
	}

	return result, nil
}

// A launch counts as a success only after its own worker reported exit 0 and no reason.
func TestTrust(t *testing.T) {
	t.Parallel()

	launchID := typeid.New("agent_launch", time.Now(), idbytes.New())

	for _, outcome := range []domain.Outcome{
		domain.Succeeded, domain.Failed, domain.TimedOut, domain.Lost, domain.Cancelled, "",
	} {
		for _, exit := range []*int{nil, new(int), new(1)} {
			for _, reason := range []string{"", harnessFailed} {
				var sent domain.Result

				sent.Stdout, sent.Outcome, sent.ExitCode, sent.Reason = "out", outcome, exit, reason

				valid := outcome != "" && outcome != domain.Cancelled
				if outcome == domain.Succeeded {
					valid = exit != nil && *exit == 0 && reason == ""
				}

				sent.LaunchID = launchID
				checkTrust(t, launchID, sent, valid)

				sent.LaunchID = "another"
				checkTrust(t, launchID, sent, false)
			}
		}
	}
}

func checkTrust(t *testing.T, launchID string, sent domain.Result, valid bool) {
	t.Helper()

	var want domain.Result

	want.LaunchID, want.Outcome = launchID, domain.Lost
	want.Reason = "result-invalid-workload-may-still-run" // Nobody knows the rest.

	if valid {
		want = sent
	}

	got, err := read(t, &outside{"", nil, nil, false, nil, &sent}, launchID)
	if err != nil || got != want {
		t.Errorf("sent %+v, got %+v, %v", sent, got, err)
	}
}

// A launch without a result never counts as a success, and only an open or unknown one is
// an error.
func TestEnding(t *testing.T) {
	t.Parallel()

	launchID := typeid.New("agent_launch", time.Now(), idbytes.New())

	for _, test := range []struct {
		err     error
		outcome domain.Outcome
		reason  string
	}{
		{domain.ErrLaunchUnreadable, domain.Lost, "result-invalid-workload-may-still-run"},
		{domain.ErrLaunchFailed, domain.Lost, "execution-failed-workload-may-still-run"},
		{domain.ErrLaunchSilent, domain.Lost, "heartbeat-timeout-workload-may-still-run"},
		{domain.ErrLaunchOverran, domain.TimedOut, "execution-timeout-workload-may-still-run"},
		{domain.ErrLaunchNotTaken, domain.TimedOut, "activity-not-started"},
		{domain.ErrLaunchPending, "", ""},
		{domain.ErrLaunchNotFound, "", ""},
		{domain.ErrLaunchUnavailable, "", ""},
		{errOutside, "", ""},
	} {
		var want domain.Result

		if test.outcome != "" {
			want.LaunchID, want.Outcome, want.Reason = launchID, test.outcome, test.reason
		}

		got, err := read(t, &outside{"", test.err, nil, false, nil, nil}, launchID)
		if got != want || (err != nil) != (test.outcome == "") ||
			err != nil && !errors.Is(err, test.err) {
			t.Errorf("after %v: got %+v, %v", test.err, got, err)
		}
	}

	// Only the whole ID counts, not its suffix alone.
	suffix := strings.TrimPrefix(launchID, "agent_launch_")
	for _, id := range []string{"", "another", strings.ToUpper(launchID), suffix} {
		_, err := read(t, &outside{"", errOutside, nil, false, nil, nil}, id)
		if !errors.Is(err, domain.ErrLaunchNotFound) {
			t.Errorf("the ID %q got %v", id, err)
		}
	}
}
