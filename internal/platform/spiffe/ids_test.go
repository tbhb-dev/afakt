// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

func prodTrustDomain(tb testing.TB) spiffe.TrustDomain {
	tb.Helper()

	parsed, err := spiffe.ParseTrustDomain("prod.example.com")
	if err != nil {
		tb.Fatal(err)
	}

	return parsed
}

func TestParseTrustDomain(t *testing.T) {
	t.Parallel()

	if got := prodTrustDomain(t).String(); got != "prod.example.com" {
		t.Errorf("got %q", got)
	}

	for _, name := range []string{
		"", "Prod.example.com", "prod.example.com/server", "spiffe://prod.example.com",
		"prod example", "user@example.com", "example.com:8443",
	} {
		got, err := spiffe.ParseTrustDomain(name)
		if !errors.Is(err, spiffe.ErrID) || got != (spiffe.TrustDomain{}) {
			t.Errorf("parse %q: got %q, %v", name, got, err)
		}
	}
}

// A certificate has an ID as a URI, also the authority's with the trust domain's own.
func TestURL(t *testing.T) {
	t.Parallel()

	if got := prodTrustDomain(t).URL().String(); got != "spiffe://prod.example.com" {
		t.Errorf("the trust domain's is %q", got)
	}

	var (
		nobody spiffe.ID
		none   spiffe.TrustDomain
	)

	if nobody.URL().String() != "" || none.URL().String() != "" {
		t.Errorf("zero values have the URIs %q and %q", nobody.URL(), none.URL())
	}
}

// Each kind has one path, and reads back as itself.
func TestEachKind(t *testing.T) {
	t.Parallel()

	const part = "01kd2y8m3zf5s9q7v4x6n0t1ab"

	prod := prodTrustDomain(t)
	right := func(got spiffe.ID, err error) spiffe.ID {
		if err != nil {
			t.Fatal(err)
		}

		return got
	}

	for _, row := range []struct {
		id   spiffe.ID
		kind spiffe.Kind
		part string
		text string
	}{
		{spiffe.ServerID(prod), spiffe.KindServer, "", "/server"},
		{right(spiffe.WorkerID(prod, part)), spiffe.KindWorker, part, "/worker/" + part},
		{right(spiffe.WorkloadID(prod, part)), spiffe.KindWorkload, part, "/workload/" + part},
		{right(spiffe.WorkerTokenID(prod, part)), spiffe.KindWorkerToken, part, "/worker-token/" + part},
		{right(spiffe.AFID(prod, part)), spiffe.KindAF, part, "/af/" + part},
		{right(spiffe.AFTokenID(prod, part)), spiffe.KindAFToken, part, "/af-token/" + part},
		{
			right(spiffe.Audience(prod, spiffe.ServiceWorkerAPI)),
			spiffe.KindAudience, "worker-api", "/service/worker-api",
		},
		{
			right(spiffe.Audience(prod, spiffe.ServiceWorkloadAPI)),
			spiffe.KindAudience, "workload-api", "/service/workload-api",
		},
		{right(spiffe.Audience(prod, spiffe.ServiceLLM)), spiffe.KindAudience, "llm", "/service/llm"},
		{right(spiffe.Audience(prod, spiffe.ServiceAPI)), spiffe.KindAudience, "api", "/service/api"},
		{
			right(spiffe.Audience(prod, spiffe.ServiceAFAPI)),
			spiffe.KindAudience, "af-api", "/service/af-api",
		},
	} {
		want := "spiffe://prod.example.com" + row.text
		if row.id.String() != want || row.id.URL().String() != want ||
			row.id.Kind() != row.kind || row.id.Part() != row.part ||
			row.id.TrustDomain() != prod {
			t.Errorf(
				"got %s of kind %d with %q, want %s",
				row.id,
				row.id.Kind(),
				row.id.Part(),
				want,
			)
		}

		read, err := spiffe.ParseID(want)
		if err != nil || read != row.id {
			t.Errorf("parse %s: got %s, %v", want, read, err)
		}
	}
}

// The database's migration writes a worker's entry as worker/ID, so this path stays.
func TestWorkerPath(t *testing.T) {
	t.Parallel()

	const part = "01kd2y8m3zf5s9q7v4x6n0t1ab"

	worker, err := spiffe.WorkerID(prodTrustDomain(t), part)
	if err != nil {
		t.Fatal(err)
	}

	got := spiffe.WorkerPath(part)
	if got != "worker/"+part || worker.URL().Path != "/"+got {
		t.Errorf("got %q, and the ID has %q", got, worker.URL().Path)
	}
}

// The issuer lists an af sign-in's certificate as af/ID, apart from the entry of a worker
// with the same ID.
func TestAFPath(t *testing.T) {
	t.Parallel()

	const part = "01kd2y8m3zf5s9q7v4x6n0t1ab"

	signIn, err := spiffe.AFID(prodTrustDomain(t), part)
	if err != nil {
		t.Fatal(err)
	}

	got := spiffe.AFPath(part)
	if got != "af/"+part || signIn.URL().Path != "/"+got {
		t.Errorf("got %q, and the ID has %q", got, signIn.URL().Path)
	}

	if got == spiffe.WorkerPath(part) {
		t.Errorf("a worker with the same ID has the entry %q too", got)
	}
}

func TestInvalidIDs(t *testing.T) {
	t.Parallel()

	const base = "spiffe://prod.example.com"

	for _, value := range []string{
		"", base, base + "/", "https://prod.example.com/server", "spiffe:///server",
		base + "/server/", base + "/server/1", base + "/servers",
		base + "/worker", base + "/worker/", base + "/worker/a/b", base + "/worker/..",
		base + "/workload/a/supervisor", base + "/worker-token", base + "/worker-token/a/b",
		base + "/af", base + "/af/", base + "/af/a/b", base + "/af-token", base + "/af-token/a/b",
		base + "/service", base + "/service/other", base + "/service/api/1",
		base + "/agent/a", base + "/worker/a%2Fb", base + "/worker/a?b", base + "/worker/a#b",
	} {
		got, err := spiffe.ParseID(value)
		if !errors.Is(err, spiffe.ErrID) || got != (spiffe.ID{}) {
			t.Errorf("parse %q: got %q, %v", value, got, err)
		}
	}

	prod := prodTrustDomain(t)
	for _, part := range []string{"", ".", "..", "a/b", "a b"} {
		_, err := spiffe.WorkerID(prod, part)
		if !errors.Is(err, spiffe.ErrID) {
			t.Errorf("worker %q: got %v", part, err)
		}
	}

	_, noDomain := spiffe.WorkloadID(spiffe.TrustDomain{}, "a")
	_, noService := spiffe.Audience(prod, "other")

	if !errors.Is(noDomain, spiffe.ErrID) || !errors.Is(noService, spiffe.ErrID) {
		t.Errorf("got %v and %v", noDomain, noService)
	}

	if zero := spiffe.ServerID(spiffe.TrustDomain{}); zero != (spiffe.ID{}) || zero.String() != "" {
		t.Errorf("the server of no trust domain is %q", zero)
	}
}
