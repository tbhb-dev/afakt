// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const webhookValue = "made-up-webhook-secret-for-test-" // 32 characters, then the ID.

func webhookRecord(id string, created int64) secret.Secret {
	record := imageToken(id, created)
	record.Type = secret.GitHubWebhookKey

	return record
}

func (fix fixture) keep(record secret.Secret) {
	fix.database.records[record.ID] = record
	_, _ = fix.values.Put(context.Background(), keyOf(record),
		item(record.Type, webhookValue+record.ID))
}

// The receiver gets the newest secret of its type, or nothing. It never gets an older one.
func TestGrantWebhookCheck(t *testing.T) {
	t.Parallel()

	past := time.Now().Add(-time.Hour)
	state := func(state secret.State) func(*secret.Secret) {
		return func(r *secret.Secret) { r.State = state }
	}
	ends := func(expiry secret.Expiry) func(*secret.Secret) {
		return func(r *secret.Secret) { r.Expiry, r.ExpiresAt = expiry, past }
	}

	for name, test := range map[string]struct {
		change func(*secret.Secret) // Of a newer record, "b".
		want   string               // The ID of the granted one, or none.
	}{
		"unchecked":     {state(secret.Unchecked), "b"},
		"estimated end": {ends(secret.ExpiryEstimated), "b"},
		"expired":       {ends(secret.ExpiryExact), ""},
		"missing":       {state(secret.Missing), ""},
		"rotate":        {state(secret.NeedsRotation), ""},
		"other project": {func(r *secret.Secret) { r.ProjectID = "p2" }, "a"},
		"other type":    {func(r *secret.Secret) { r.Type = secret.AnthropicAPIKey }, "a"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix, newer := newFixture(), webhookRecord("b", 2)
			test.change(&newer)
			fix.keep(webhookRecord("a", 1))
			fix.keep(newer)
			checkWebhookGrant(t, fix, test.want)
		})
	}
}

// checkWebhookGrant expects a grant of the secret want with its entry, or else a refusal
// without one.
func checkWebhookGrant(t *testing.T, fix fixture, want string) {
	t.Helper()

	grant, err := fix.service.GrantWebhookCheck(t.Context(), "p1")
	entries := fix.database.entries

	if want == "" {
		if !errors.Is(err, secrets.ErrUnusable) || len(entries) != 0 {
			t.Error("not refused without entries:", grant.SecretID, err, entries)
		}

		return
	}

	if err != nil || string(grant.Value()) != webhookValue+want || len(entries) != 1 ||
		entries[0].Part != secret.WebhookReceiver || entries[0].LaunchID != "" ||
		entries[0].Purpose != secret.WebhookSignature {
		t.Errorf("got %v, entries %+v", err, entries)
	}
}

// Neither a gateway nor an image pull takes the type, and without the lock, a list of
// secrets, or a turn, there's no grant.
func TestWebhookSecretRefusals(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	_, none := fix.service.GrantWebhookCheck(t.Context(), "p1")
	fix.keep(webhookRecord("a", 1))
	_, model := fix.service.GrantModelRequests(t.Context(), "a", "launch")
	_, image := fix.service.GrantImagePull(t.Context(), "p1")

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	_, turn := fix.service.GrantWebhookCheck(ended, "p1")
	fix.database.listErr = errDown
	_, list := fix.service.GrantWebhookCheck(t.Context(), "p1")
	fix.lock.err = errDown
	_, lock := fix.service.GrantWebhookCheck(t.Context(), "p1")

	if !errors.Is(none, secrets.ErrNoWebhookSecret) || !errors.Is(model, secrets.ErrNotAllowed) ||
		!errors.Is(image, workload.ErrNoImageToken) || !errors.Is(turn, context.Canceled) ||
		!errors.Is(list, errDown) || !errors.Is(lock, errDown) || len(fix.database.entries) != 0 {
		t.Error(none, model, image, turn, list, lock, fix.database.entries)
	}
}

// slowItems gives out no value until unlock closes, as while a person is at a prompt.
type slowItems struct {
	secrets.ValueStore

	unlock chan struct{}
}

func (s *slowItems) Get(ctx context.Context, key string) ([]byte, error) {
	<-s.unlock

	return s.ValueStore.Get(ctx, key)
}

// The start doesn't wait for the read, the stop does, and each failed read has one line in
// the log. No line has the value.
func TestWebhookKeyFollow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fix, unlock := newFixture(), make(chan struct{})
		fix.keep(webhookRecord("a", 1))
		log := slog.New(slog.NewTextHandler(fix.output, nil))
		values := &slowItems{fix.values, unlock}
		service := secrets.New(fix.database, values, fix.database, fix.lock, log, "d1")
		key := secrets.NewWebhookKey(service, "p1")
		stop := key.Follow(t.Context(), newCFix().cr)
		early := len(key.Value().Reveal())

		synctest.Wait()
		close(unlock)
		synctest.Wait()

		read := string(key.Value().Reveal())

		stop()
		checkStopWaits(t, key, values)
		fix.values.Fail(secret.ErrSecretStoreLocked)
		key.Read(t.Context())

		if early != 0 || read != webhookValue+"a" || len(key.Value().Reveal()) != 0 ||
			strings.Count(fix.output.String(), "has no secret") != 1 ||
			strings.Contains(fix.output.String(), webhookValue) {
			t.Error(early, read, fix.output)
		}
	})
}

// checkStopWaits expects no end of the stop while a read runs.
func checkStopWaits(t *testing.T, key *secrets.WebhookKey, values *slowItems) {
	t.Helper()

	values.unlock = make(chan struct{})
	stop, stopped := key.Follow(t.Context(), newCFix().cr), make(chan struct{})

	synctest.Wait()

	go func() {
		stop()
		close(stopped)
	}()

	synctest.Wait()

	select {
	case <-stopped:
		t.Error("the stop didn't wait for the read")
	default:
	}

	close(values.unlock)
	<-stopped
}

// holdLog holds the first read that got its grant, before the read stores the value.
type holdLog struct {
	slog.Handler

	held *atomic.Bool
	end  chan struct{}
}

func (holdLog) Enabled(context.Context, slog.Level) bool { return true }

func (h holdLog) Handle(_ context.Context, record slog.Record) error {
	granted := record.Message == "the webhook receiver has its secret"
	if granted && h.held.CompareAndSwap(false, true) {
		<-h.end
	}

	return nil
}

// The read at start ends after the read that follows a create, and the newer secret stays.
// The create doesn't fail when its read does, and then the receiver has no secret.
func TestWebhookKeyReads(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fix, end := newFixture(), make(chan struct{})
		log := slog.New(holdLog{slog.DiscardHandler, new(atomic.Bool), end})
		service := secrets.New(fix.database, fix.values, fix.database, fix.lock, log, "d1")
		providers := make(map[secret.Type]secrets.Provider)
		providers[secret.GitHubWebhookKey] = newCFix().prov
		creator := secrets.NewCreator(service, providers, newCFix().homes, nil)
		key := secrets.NewWebhookKey(service, "p1")

		fix.keep(webhookRecord("a", 0))

		create := func(name, value string) {
			var request secrets.NewSecret

			request.Record.ProjectID, request.Record.Name = "p1", name
			request.Record.Type = secret.GitHubWebhookKey
			request.Data = dataOf(request.Record.Type, value)

			_, err := creator.Create(t.Context(), request)
			if err != nil {
				t.Error(err)
			}
		}

		stop := key.Follow(t.Context(), creator)
		defer stop()

		synctest.Wait()

		newer := webhookValue + "newer"
		go create("newer", newer)

		synctest.Wait()
		close(end)
		synctest.Wait()

		if got := string(key.Value().Reveal()); got != newer {
			t.Errorf("after both reads: %q", got)
		}

		if printed := fmt.Sprint(key.Value()); strings.Contains(printed, newer) {
			t.Error("the value prints", printed)
		}

		// The next secret has to be the newest, and its read has to fail, after the create's
		// two calls for the status and its one to put the value.
		time.Sleep(time.Millisecond)
		fix.values.FailAfter(3, secret.ErrSecretStoreUnavailable)
		create("unread", webhookValue+"unread")

		if got := key.Value().Reveal(); len(got) != 0 {
			t.Errorf("after a failed read: %q", got)
		}
	})
}
