// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/nats-io/nats.go/jetstream"

	eventsv1 "go.tbhb.dev/afakt/api/events/v1"
	"go.tbhb.dev/afakt/internal/modules/github"
	adapter "go.tbhb.dev/afakt/internal/modules/github/internal/adapters/nats"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
)

const commit = "6dcb09b5b57875f334f61aebed695e2e4193db5e"

func limit(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)

	return ctx
}

// started is the built-in NATS, without the stream.
func started(t *testing.T) nats.Bus {
	t.Helper()

	bus, err := nats.Start(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(bus.Stop)

	return bus
}

// external is the stream for external events.
type external struct{ jetstream.Stream }

func stream(t *testing.T, bus nats.Bus) external {
	t.Helper()

	client, err := bus.JetStream()
	if err != nil {
		t.Fatal(err)

		return external{Stream: nil}
	}

	found, err := client.Stream(limit(t), adapter.Stream)
	if err != nil {
		t.Fatal(err)

		return external{Stream: nil}
	}

	return external{Stream: found}
}

// The stream has its settings, and a second call leaves it as it is.
func TestSetUp(t *testing.T) {
	t.Parallel()

	bus := started(t)

	for range 2 {
		err := adapter.SetUp(limit(t), bus)
		if err != nil {
			t.Fatal(err)
		}
	}

	events := stream(t, bus)
	if events.Stream == nil {
		return
	}

	cfg := events.CachedInfo().Config
	got := fmt.Sprint(cfg.Name, cfg.Subjects, cfg.MaxAge, cfg.MaxBytes, cfg.MaxMsgSize,
		cfg.Discard, cfg.Duplicates, cfg.Storage, cfg.Replicas)
	want := fmt.Sprint("AFAKT_EXTERNAL_EVENTS", []string{"afakt.external.>"}, 72*time.Hour,
		64<<20, 9<<10, jetstream.DiscardOld, 2*time.Minute, jetstream.FileStorage, 1)

	if got != want {
		t.Error("stream:", got, "want:", want)
	}
}

// checkEvent compares a whole message of the stream, so that nothing else can be in it,
// and checks it against its schema.
func checkEvent(t *testing.T, events external, seq uint64, subject, want string) {
	t.Helper()

	message, err := events.GetMsg(limit(t), seq)
	if err != nil {
		t.Fatal(err)

		return
	}

	data, err := eventsv1.Schemas.ReadFile("external-pull-changed.json")
	if err != nil {
		t.Fatal(err)
	}

	var (
		schema          jsonschema.Schema
		event, expected map[string]any
	)

	err = errors.Join(json.Unmarshal(data, &schema), json.Unmarshal(message.Data, &event),
		json.Unmarshal([]byte(want), &expected))
	if err != nil {
		t.Fatal(err)
	}

	if message.Subject != subject || !reflect.DeepEqual(event, expected) {
		t.Errorf("%s: %s, want %s: %s", message.Subject, message.Data, subject, want)
	}

	schema.Ref = "#/$defs/ExternalPullChanged"

	resolved, err := schema.Resolve(nil)
	if err == nil {
		err = resolved.Validate(event)
	}

	if err != nil {
		t.Error("against the schema:", err)
	}
}

func TestPublish(t *testing.T) {
	t.Parallel()

	bus := started(t)

	err := adapter.SetUp(limit(t), bus)
	if err != nil {
		t.Fatal(err)
	}

	zone := time.FixedZone("", 3600)
	full := github.Webhook{
		ID: "github:72d3162e", Time: time.Date(2026, 1, 15, 11, 0, 0, 5, zone), Kind: "pull",
		Record: "42", RepositoryID: "1296269", Version: commit,
		ChangedAt: time.Date(2026, 1, 15, 10, 30, 0, 0, zone),
	}
	bare := full
	bare.ID, bare.ChangedAt = "github:bare", time.Time{}

	// The second one is a repeat, which NATS drops.
	for _, webhook := range []github.Webhook{full, full, bare} {
		err = adapter.Publish(limit(t), bus, webhook)
		if err != nil {
			t.Fatal(err)
		}
	}

	events := stream(t, bus)
	if events.Stream == nil {
		return
	}

	if count := events.CachedInfo().State.Msgs; count != 2 {
		t.Fatal("events:", count)
	}

	const (
		subject = "afakt.external.github.1296269.pull"
		rest    = `","source":"https://github.com","type":"dev.afakt.external.pull.changed",` +
			`"time":"2026-01-15T10:00:00Z","data":{"kind":"pull","id":"42",` +
			`"repositoryID":"1296269","version":"` + commit + `"`
		first = `{"specversion":"1.0","id":"github:72d3162e` + rest +
			`,"changedAt":"2026-01-15T09:30:00Z"}}`
		second = `{"specversion":"1.0","id":"github:bare` + rest + `}}`
	)

	checkEvent(t, events, 1, subject, first)
	checkEvent(t, events, 2, subject, second)
}

// Without the stream, a publish fails and says so.
func TestPublishWithoutStream(t *testing.T) {
	t.Parallel()

	bus := started(t)

	err := bus.EnableStreams()
	if err != nil {
		t.Fatal(err)
	}

	err = adapter.Publish(limit(t), bus, github.Webhook{
		ID: "github:1", Time: time.Now(), Kind: "pull", Record: "1", RepositoryID: "2",
		Version: commit, ChangedAt: time.Time{},
	})
	if err == nil || !strings.HasPrefix(err.Error(), "publish to AFAKT_EXTERNAL_EVENTS: ") {
		t.Error("published without a stream:", err)
	}
}
