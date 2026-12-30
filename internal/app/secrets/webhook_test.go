// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	record.Type = secret.GitHubWebhookSecret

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

	for name, test := range map[string]struct {
		change func(*secret.Secret) // Of a newer record, "b".
		want   string
		err    error
	}{
		"unchecked":     {func(r *secret.Secret) { r.State = secret.Unchecked }, "b", nil},
		"estimated end": {func(r *secret.Secret) { r.Expiry, r.ExpiresAt = secret.ExpiryEstimated, past }, "b", nil},
		"expired": {
			func(r *secret.Secret) { r.Expiry, r.ExpiresAt = secret.ExpiryExact, past },
			"", secrets.ErrUnusable,
		},
		"missing":       {func(r *secret.Secret) { r.State = secret.Missing }, "", secrets.ErrUnusable},
		"rotate":        {func(r *secret.Secret) { r.State = secret.NeedsRotation }, "", secrets.ErrUnusable},
		"other project": {func(r *secret.Secret) { r.ProjectID = "p2" }, "a", nil},
		"other type":    {func(r *secret.Secret) { r.Type = secret.AnthropicAPIKey }, "a", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fix, newer := newFixture(), webhookRecord("b", 2)
			test.change(&newer)
			fix.keep(webhookRecord("a", 1))
			fix.keep(newer)

			grant, err := fix.service.GrantWebhookCheck(t.Context(), "p1")
			if !errors.Is(err, test.err) || grant.SecretID != test.want {
				t.Fatalf("got %q, %v", grant.SecretID, err)
			}

			entries := fix.database.entries
			if test.err != nil {
				if len(entries) != 0 {
					t.Error("a refusal left entries", entries)
				}

				return
			}

			if string(grant.Value()) != webhookValue+test.want || len(entries) != 1 ||
				entries[0].Part != secret.WebhookReceiver ||
				entries[0].Purpose != secret.WebhookSignature || entries[0].LaunchID != "" {
				t.Errorf("value or entries: %+v", entries)
			}
		})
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

// holdLog holds the first read that got its grant, before the read stores the value.
type holdLog struct {
	slog.Handler

	held *atomic.Bool
	end  chan struct{}
}

func (h holdLog) Handle(_ context.Context, record slog.Record) error {
	if record.Message == "the webhook receiver has its secret" && h.held.CompareAndSwap(false, true) {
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
		log := slog.New(holdLog{slog.NewTextHandler(io.Discard, nil), new(atomic.Bool), end})
		service := secrets.New(fix.database, fix.values, fix.database, fix.lock, log, "d1")
		creator := secrets.NewCreator(service, map[secret.Type]secrets.Provider{
			secret.GitHubWebhookSecret: newCFix().prov,
		}, newCFix().homes, nil)
		key := secrets.NewWebhookKey(service, "p1")
		creator.Feed(key)
		fix.keep(webhookRecord("a", 0))

		create := func(name, value string) {
			var request secrets.NewSecret

			request.Record.ProjectID, request.Record.Name = "p1", name
			request.Record.Type = secret.GitHubWebhookSecret
			request.Data = dataOf(request.Record.Type, value)

			_, err := creator.Create(t.Context(), request)
			if err != nil {
				t.Error(err)
			}
		}

		go key.Read(t.Context())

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

		time.Sleep(time.Millisecond) // The next secret is then the newest.
		fix.values.FailAfter(3, secret.ErrSecretStoreUnavailable) // Status twice and Put work.
		create("unread", webhookValue+"unread")

		if got := key.Value().Reveal(); len(got) != 0 {
			t.Errorf("after a failed read: %q", got)
		}
	})
}
