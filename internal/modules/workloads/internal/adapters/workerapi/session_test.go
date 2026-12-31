// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// afterRenewal is past the moment of a renewal, and before the certificate ends.
const afterRenewal = 45 * time.Minute

// working returns a stand, and the session of a worker that has joined it and
// sent one report.
func working(t testing.TB, s *stand) (*home, *app.Session) {
	t.Helper()

	h := joined(t, s)
	session := newSession(h.member(s))

	mustReport(t, session)

	return h, session
}

func mustReport(t testing.TB, session *app.Session) {
	t.Helper()

	status, err := report(t.Context(), session)
	if err != nil || status != http.StatusOK {
		t.Fatalf("report: %d, %v", status, err)
	}
}

// last returns the newest request of a path.
func (s *stand) last(path string) seen {
	s.t.Helper()

	var found seen

	for _, request := range s.all() {
		if request.path == path {
			found = request
		}
	}

	return found
}

func TestSessionStartsWithAStatement(t *testing.T) {
	t.Parallel()

	s := start(t)
	_, _ = working(t, s)

	renewal, sent := s.last(renewPath), s.last(reportPath)
	if s.count(renewPath) != 1 || renewal.proof == "" || renewal.certificate != "" ||
		sent.certificate == "" {
		t.Fatalf("renewal %+v, report %+v", renewal, sent)
	}

	// The next request has the same certificate and the same connection.
	_, again := working(t, start(t))
	mustReport(t, again)
}

// The wall clock moves on while every timer stands still, as in a sleep.
func TestAfterASleep(t *testing.T) {
	t.Parallel()

	for name, asleep := range map[string]time.Duration{
		"three hours": 3 * time.Hour, "thirty days": 30 * 24 * time.Hour,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s := start(t)
			_, session := working(t, s)
			before := s.last(reportPath)

			s.sleep(asleep)
			mustReport(t, session)
			mustReport(t, session)

			renewal, sent := s.last(renewPath), s.last(reportPath)
			if s.count(renewPath) != 2 || renewal.proof == "" || renewal.certificate != "" ||
				sent.certificate == before.certificate {
				t.Fatalf("%d renewals, the last %+v, report %+v", s.count(renewPath), renewal, sent)
			}
		})
	}
}

// Before its end, a certificate is its own proof, and each renewal has a new key.
func TestRenewalShowsTheCertificate(t *testing.T) {
	t.Parallel()

	s := start(t)
	_, session := working(t, s)
	first := s.last(reportPath)

	s.sleep(afterRenewal)
	mustReport(t, session)

	renewal, sent := s.last(renewPath), s.last(reportPath)
	if renewal.proof != "" || renewal.certificate != first.certificate ||
		sent.certificate == first.certificate || sent.connection == first.connection {
		t.Fatalf("first %+v, renewal %+v, report %+v", first, renewal, sent)
	}
}

// held keeps a request open until release is closed.
func held(arrived chan<- struct{}, release <-chan struct{}) fault {
	return func(writer http.ResponseWriter, _ *http.Request) {
		arrived <- struct{}{}

		<-release
		writer.WriteHeader(http.StatusOK)
	}
}

func TestOpenRequestFinishesOnTheOldConnection(t *testing.T) {
	t.Parallel()

	s := start(t)
	_, session := working(t, s)
	arrived, release := make(chan struct{}), make(chan struct{})
	open := make(chan error, 1)

	s.fail(reportPath, held(arrived, release))

	go func() {
		_, err := report(t.Context(), session)
		open <- err
	}()

	<-arrived

	old := s.last(reportPath)

	s.sleep(afterRenewal)

	for range 3 {
		mustReport(t, session)

		sent := s.last(reportPath)
		if sent.certificate == old.certificate || sent.connection == old.connection {
			t.Fatalf("a new request has the old certificate: %+v", sent)
		}
	}

	close(release)

	err := <-open
	if err != nil {
		t.Fatalf("the open request: %v", err)
	}
}

// A server that refuses the certificate in its answer gets a statement at once.
func TestRefusedRenewal(t *testing.T) {
	t.Parallel()

	s := start(t)
	_, session := working(t, s)

	s.fail(renewPath, answers(http.StatusUnauthorized, "InvalidCertificate"))
	s.sleep(afterRenewal)
	mustReport(t, session)

	renewal := s.last(renewPath)
	if s.count(renewPath) != 3 || renewal.proof == "" || renewal.certificate != "" {
		t.Fatalf("%d renewals, the last %+v", s.count(renewPath), renewal)
	}
}

// A server that refuses the certificate at the handshake gets a statement, at
// once or at the next try.
func TestRefusedHandshake(t *testing.T) {
	t.Parallel()

	s := start(t)
	_, session := working(t, s)

	s.cut()
	s.rejects.Store(true)
	s.sleep(afterRenewal)

	// The server also refuses the new certificate, so the requests fail.
	for range 2 {
		_, _ = report(t.Context(), session)
		s.sleep(time.Minute)
	}

	renewal := s.last(renewPath)
	if s.count(renewPath) < 2 || renewal.proof == "" || renewal.certificate != "" {
		t.Fatalf("%d renewals, the last %+v", s.count(renewPath), renewal)
	}

	s.rejects.Store(false)
	s.sleep(time.Minute)
	mustReport(t, session)
}

// A request that the server refuses for its certificate has the next one renew
// with a statement.
func TestRefusedRequest(t *testing.T) {
	t.Parallel()

	s := start(t)
	_, session := working(t, s)

	s.fail(reportPath, answers(http.StatusUnauthorized, "InvalidCertificate"))

	_, err := report(t.Context(), session)
	if !errors.Is(err, app.ErrCertificateRefused) {
		t.Fatal(err)
	}

	mustReport(t, session)

	if s.count(renewPath) != 2 || s.last(renewPath).proof == "" {
		t.Fatalf("%d renewals, the last %+v", s.count(renewPath), s.last(renewPath))
	}
}

// ran waits for [app.Session.Run] to return.
func ran(t testing.TB, ended <-chan error) error {
	t.Helper()

	select {
	case err := <-ended:
		return err
	case <-time.After(30 * time.Second):
		t.Fatal("the session runs on")

		return nil
	}
}

// running runs the session in the background.
func running(ctx context.Context, session *app.Session) <-chan error {
	ended := make(chan error, 1)

	go func() { ended <- session.Run(ctx) }()

	return ended
}

// Nothing goes out after the server has said that the worker is removed, whether
// a request of the worker or a renewal hears it.
func TestRemovedWorker(t *testing.T) {
	t.Parallel()

	for name, hear := range map[string]func(s *stand, session *app.Session){
		"at a request": func(s *stand, session *app.Session) {
			_, err := report(s.t.Context(), session)
			if !errors.Is(err, workloads.ErrRemoved) {
				s.t.Error(err)
			}
		},
		"at a renewal": func(s *stand, _ *app.Session) { s.sleep(afterRenewal) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s := start(t)
			h, session := working(t, s)

			s.remove()

			// A session that hears it at a renewal looks at the clock at its start.
			if name == "at a renewal" {
				hear(s, session)
			}

			ended := running(t.Context(), session)

			if name == "at a request" {
				hear(s, session)
			}

			err := ran(t, ended)
			if !errors.Is(err, workloads.ErrRemoved) {
				t.Fatal("Run returned", err)
			}

			sent := len(s.all())

			for range 3 {
				s.sleep(time.Hour)

				_, err = report(t.Context(), session)
				if !errors.Is(err, workloads.ErrRemoved) {
					t.Error(err)
				}
			}

			if len(s.all()) != sent {
				t.Errorf("%d requests after the removal", len(s.all())-sent)
			}

			// The session ends nothing of the worker's: its file stays.
			_, err = h.folder().Read()
			if err != nil {
				t.Error(err)
			}
		})
	}
}

// A session that's left running after a leave makes no new lasting key.
func TestSessionAfterLeave(t *testing.T) {
	t.Parallel()

	s := start(t)
	h, session := working(t, s)

	err := app.NewJoiner(h.member(s)).Leave(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}

	read := 0
	h.before = func(step string) error {
		if step == "read the key" || step == "sign" {
			read++
		}

		return nil
	}

	s.sleep(3 * time.Hour)

	_, err = report(t.Context(), session)
	if !errors.Is(err, app.ErrNoServer) || read != 0 {
		t.Fatalf("%v, after %d uses of the key", err, read)
	}

	_, err = app.NewSession(h.member(s), silent())
	if !errors.Is(err, app.ErrNoServer) {
		t.Fatal(err)
	}
}

// Each answer's bundle goes into the file, unless it's older than that one.
func TestTrustBundle(t *testing.T) {
	t.Parallel()

	s := start(t)
	h, session := working(t, s)

	for _, step := range []struct {
		answered uint64
		kept     uint64
	}{{5, 5}, {3, 5}, {6, 6}} {
		s.sequence = step.answered
		s.sleep(3 * time.Hour)
		mustReport(t, session)

		server, err := h.folder().Read()
		if err != nil {
			t.Fatal(err)
		}

		if got := sequence(t, server.TrustBundle); got != step.kept {
			t.Errorf("after %d, the file has %d, want %d", step.answered, got, step.kept)
		}
	}
}

// The rest of the worker gets the generated client over the session.
func TestSessionClient(t *testing.T) {
	t.Parallel()

	s := start(t)
	_, session := working(t, s)

	client, err := workerapi.SessionClient(session)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	got, err := client.GetWhoamiWithResponse(t.Context())
	if err != nil || got == nil || got.JSON200 == nil || got.JSON200.Id != "worker1" {
		t.Fatal(got, err)
	}
}

func sequence(t testing.TB, bundle jsontext.Value) uint64 {
	t.Helper()

	var read struct {
		Sequence uint64 `json:"spiffe_sequence"`
	}

	unmarshal(t, bundle, &read)

	return read.Sequence
}

func unmarshal(t testing.TB, text []byte, into any) {
	t.Helper()

	err := json.Unmarshal(text, into)
	if err != nil {
		t.Fatal(err)
	}
}
