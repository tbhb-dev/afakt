// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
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
func working(t *testing.T, server *stand) (*home, *app.Session) {
	t.Helper()

	computer := joined(t, server)
	session := newSession(computer.member(server))

	mustReport(t, session)

	return computer, session
}

func mustReport(t *testing.T, session *app.Session) {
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

	server := start(t)
	_, _ = working(t, server)

	renewal, sent := server.last(renewPath), server.last(reportPath)
	if server.count(renewPath) != 1 || renewal.proof == "" || renewal.certificate != "" ||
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

			server := start(t)
			_, session := working(t, server)
			before := server.last(reportPath)

			server.sleep(asleep)
			mustReport(t, session)
			mustReport(t, session)

			renewal, sent := server.last(renewPath), server.last(reportPath)
			if server.count(renewPath) != 2 || renewal.proof == "" || renewal.certificate != "" ||
				sent.certificate == before.certificate {
				t.Fatalf(
					"%d renewals, the last %+v, report %+v",
					server.count(renewPath),
					renewal,
					sent,
				)
			}
		})
	}
}

// Before its end, a certificate is its own proof, and each renewal has a new key.
func TestRenewalShowsTheCertificate(t *testing.T) {
	t.Parallel()

	server := start(t)
	_, session := working(t, server)
	first := server.last(reportPath)

	server.sleep(afterRenewal)
	mustReport(t, session)

	renewal, sent := server.last(renewPath), server.last(reportPath)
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

	server := start(t)
	_, session := working(t, server)
	arrived, release := make(chan struct{}), make(chan struct{})
	open := make(chan error, 1)

	server.fail(reportPath, held(arrived, release))

	go func() {
		_, err := report(t.Context(), session)
		open <- err
	}()

	<-arrived

	old := server.last(reportPath)

	server.sleep(afterRenewal)

	for range 3 {
		mustReport(t, session)

		sent := server.last(reportPath)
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

	server := start(t)
	_, session := working(t, server)

	server.fail(renewPath, answers(http.StatusUnauthorized, "InvalidCertificate"))
	server.sleep(afterRenewal)
	mustReport(t, session)

	renewal := server.last(renewPath)
	if server.count(renewPath) != 3 || renewal.proof == "" || renewal.certificate != "" {
		t.Fatalf("%d renewals, the last %+v", server.count(renewPath), renewal)
	}
}

// A server that refuses the certificate at the handshake gets a statement, at
// once or at the next try.
func TestRefusedHandshake(t *testing.T) {
	t.Parallel()

	server := start(t)
	_, session := working(t, server)

	server.cut()
	server.rejects.Store(true)
	server.sleep(afterRenewal)

	// The server also refuses the new certificate, so the requests fail.
	for range 2 {
		_, _ = report(t.Context(), session)

		server.sleep(time.Minute)
	}

	renewal := server.last(renewPath)
	if server.count(renewPath) < 2 || renewal.proof == "" || renewal.certificate != "" {
		t.Fatalf("%d renewals, the last %+v", server.count(renewPath), renewal)
	}

	server.rejects.Store(false)
	server.sleep(time.Minute)
	mustReport(t, session)
}

// A request that the server refuses for its certificate has the next one renew
// with a statement.
func TestRefusedRequest(t *testing.T) {
	t.Parallel()

	server := start(t)
	_, session := working(t, server)

	server.fail(reportPath, answers(http.StatusUnauthorized, "InvalidCertificate"))

	_, err := report(t.Context(), session)
	if !errors.Is(err, app.ErrCertificateRefused) {
		t.Fatal(err)
	}

	mustReport(t, session)

	if server.count(renewPath) != 2 || server.last(renewPath).proof == "" {
		t.Fatalf("%d renewals, the last %+v", server.count(renewPath), server.last(renewPath))
	}
}

// ran waits for [app.Session.Run] to return.
func ran(t *testing.T, ended <-chan error) error {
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

// connected is a worker whose session has a connection to the server.
type connected struct {
	server   *stand
	computer *home
	session  *app.Session
	cancel   context.CancelFunc // Ends the context of Run.
}

func contextEnds(_ *testing.T, worker connected) { worker.cancel() }

func contextEndsAfterAFailedRenewal(t *testing.T, worker connected) {
	t.Helper()

	worker.server.fail(renewPath, answers(http.StatusInternalServerError, "Internal"))
	worker.server.sleep(afterRenewal)
	mustReport(t, worker.session)
	worker.cancel()
}

func contextEndsDuringARenewal(t *testing.T, worker connected) {
	t.Helper()

	arrived, release := make(chan struct{}, 1), make(chan struct{})

	t.Cleanup(func() { close(release) })
	worker.server.fail(renewPath, held(arrived, release))
	worker.server.sleep(afterRenewal)

	go func() {
		<-arrived
		worker.cancel()
	}()
}

func workerIsRemoved(_ *testing.T, worker connected) {
	worker.server.remove()
	worker.server.sleep(afterRenewal)
}

func workerHasLeft(t *testing.T, worker connected) {
	t.Helper()

	err := app.NewJoiner(worker.computer.member(worker.server)).Leave(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}

	worker.server.sleep(afterRenewal)
}

// However Run ends, it closes the connection that the session kept.
func TestRunClosesTheConnection(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		// ends makes Run return, by itself or with the worker's cancel.
		ends func(t *testing.T, worker connected)
		want error
	}{
		"its context ends":                        {contextEnds, nil},
		"its context ends after a failed renewal": {contextEndsAfterAFailedRenewal, nil},
		"its context ends during a renewal":       {contextEndsDuringARenewal, nil},
		"the worker is removed":                   {workerIsRemoved, workloads.ErrRemoved},
		"the worker has left":                     {workerHasLeft, app.ErrNoServer},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := start(t)
			computer, session := working(t, server)
			kept := server.last(reportPath).connection

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			test.ends(t, connected{server, computer, session, cancel})

			err := ran(t, running(ctx, session))
			if !errors.Is(err, test.want) {
				t.Fatal("Run returned", err)
			}

			server.gone(kept)
		})
	}
}

// sendsNothingMore checks a session whose worker is removed: Run has said so,
// no request arrives, and the worker's file stays.
func sendsNothingMore(t *testing.T, server *stand, computer *home, session *app.Session) {
	t.Helper()

	sent := len(server.all())

	for range 3 {
		server.sleep(time.Hour)

		_, err := report(t.Context(), session)
		if !errors.Is(err, workloads.ErrRemoved) {
			t.Error(err)
		}
	}

	if len(server.all()) != sent {
		t.Errorf("%d requests after the removal", len(server.all())-sent)
	}

	// The session ends nothing of the worker's.
	_, err := computer.folder().Read()
	if err != nil {
		t.Error(err)
	}
}

// Nothing goes out after the server has said that the worker is removed, when a
// request of the worker hears it.
func TestRemovedWorkerAtARequest(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer, session := working(t, server)

	server.remove()

	ended := running(t.Context(), session)

	_, err := report(t.Context(), session)
	if !errors.Is(err, workloads.ErrRemoved) {
		t.Error(err)
	}

	err = ran(t, ended)
	if !errors.Is(err, workloads.ErrRemoved) {
		t.Fatal("Run returned", err)
	}

	sendsNothingMore(t, server, computer, session)
}

// The same when a renewal hears it, which Run makes at its start.
func TestRemovedWorkerAtARenewal(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer, session := working(t, server)

	server.remove()
	server.sleep(afterRenewal)

	err := ran(t, running(t.Context(), session))
	if !errors.Is(err, workloads.ErrRemoved) || server.count(renewPath) != 2 {
		t.Fatalf("Run returned %v, after %d renewals", err, server.count(renewPath))
	}

	sendsNothingMore(t, server, computer, session)
}

// A session that's left running after a leave makes no new lasting key.
func TestSessionAfterLeave(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer, session := working(t, server)

	err := app.NewJoiner(computer.member(server)).Leave(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}

	read := 0
	computer.before = func(step string) error {
		if step == stepReadKey || step == stepSign {
			read++
		}

		return nil
	}

	server.sleep(3 * time.Hour)

	_, err = report(t.Context(), session)
	if !errors.Is(err, app.ErrNoServer) || read != 0 {
		t.Fatalf("%v, after %d uses of the key", err, read)
	}

	_, err = app.NewSession(computer.member(server), silent())
	if !errors.Is(err, app.ErrNoServer) {
		t.Fatal(err)
	}
}

// Each answer's bundle goes into the file, unless it's older than that one.
func TestTrustBundle(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer, session := working(t, server)

	for _, step := range []struct {
		answered uint64
		kept     uint64
	}{{5, 5}, {3, 5}, {6, 6}} {
		server.sequence = step.answered
		server.sleep(3 * time.Hour)
		mustReport(t, session)

		server, err := computer.folder().Read()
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

	server := start(t)
	_, session := working(t, server)

	client, err := workerapi.SessionClient(session)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	got, err := client.GetWhoamiWithResponse(t.Context())
	if err != nil || got == nil || got.JSON200 == nil || got.JSON200.Id != firstWorker {
		t.Fatal(got, err)
	}
}

func sequence(t *testing.T, bundle jsontext.Value) uint64 {
	t.Helper()

	var read map[string]any

	unmarshal(t, bundle, &read)

	number, ok := read["spiffe_sequence"].(float64)
	if !ok {
		t.Fatal("no sequence")
	}

	return uint64(number)
}

func unmarshal(t *testing.T, text []byte, into any) {
	t.Helper()

	err := json.Unmarshal(text, into)
	if err != nil {
		t.Fatal(err)
	}
}

// A session, too, names the worker's own time when a clock can be the cause.
func TestSessionNamesTheTime(t *testing.T) {
	t.Parallel()

	server := start(t)
	computer := joined(t, server)
	session := newSession(computer.member(server))

	server.fail(renewPath, answers(http.StatusUnauthorized, "StatementExpired"))

	_, err := report(t.Context(), session)

	var clock *app.ClockError
	if !errors.As(err, &clock) || !errors.Is(err, app.ErrStatementExpired) ||
		!strings.Contains(err.Error(), clock.Now.UTC().Format("2006-01-02T15:04")) {
		t.Fatal(err)
	}

	// The next try has a new statement.
	server.sleep(time.Second)
	mustReport(t, session)
}
