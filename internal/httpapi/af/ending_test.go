// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// later is a route that the tests add to the mux. It answers once its request's
// context has ended, with the cause.
const later = "GET /v1/later"

// open starts a request of the later route, and returns what ends it: the cause that
// the handler saw. It returns once the handler runs.
func (s *running) open(client *http.Client) func() string {
	s.t.Helper()

	request, err := http.NewRequestWithContext(s.t.Context(), http.MethodGet,
		s.url+"/v1/later", nil)
	if err != nil || request == nil {
		panic(err) // The nil analyzer follows it.
	}

	answer, err := client.Do(request)
	if err != nil || answer.StatusCode != http.StatusOK {
		s.t.Fatalf("open: %v, %v", answer, err)
	}

	s.t.Cleanup(func() { _ = answer.Body.Close() })

	return func() string {
		cause, _ := io.ReadAll(answer.Body)

		return string(cause)
	}
}

// within checks that an open request ends in a second, with this cause.
func within(t *testing.T, name string, ended func() string, cause error) {
	t.Helper()

	start := time.Now()
	got := ended()

	if took := time.Since(start); took > time.Second || got != cause.Error() {
		t.Errorf("%s: %q after %s", name, got, took)
	}
}

// An open request ends when its sign-in ends or gets another key, and no request of
// another sign-in does. A logout still gets its answer.
func TestOpenRequestEnds(t *testing.T) {
	t.Parallel()

	server := listen(t)
	other := server.open(server.signIn(idB))

	for name, end := range map[string]func(client *http.Client){
		"a deletion":  func(*http.Client) { server.delete(idA) },
		"another key": func(*http.Client) { server.issue(idA) },
		"a logout":    func(client *http.Client) { server.expect(client, session, signedOut) },
	} {
		client := server.signIn(idA)
		ended := server.open(client)

		end(client)
		within(t, name, ended, identity.ErrAFSignInEnded)
	}

	server.delete(idB)
	within(t, "the other sign-in", other, identity.ErrAFSignInEnded)
}

// An open request ends with its certificate, and the connection's next one is
// refused.
func TestOpenRequestEndsWithCertificate(t *testing.T) {
	t.Parallel()

	server := listen(t)

	id, err := spiffe.AFID(server.ca.Domain, idA)
	if err != nil {
		t.Fatal(err)
	}

	certificate := server.ca.Issue(t, []string{id.String()},
		spiffetest.Ends(time.Now().Add(2*time.Second)))
	server.list(idA, certificate.Leaf)
	client := server.client(certificate)
	ended := server.open(client)

	time.Sleep(time.Until(certificate.Leaf.NotAfter))
	within(t, "the certificate", ended, apiwire.ErrCertificateEnded)
	server.expect(client, whoami, notSignedIn)
}

// A sign-in that ends right after the check still ends the request, because the
// request is on the list before.
func TestEndRightAfterTheCheck(t *testing.T) {
	t.Parallel()

	server := listen(t)
	client := server.signIn(idA)
	server.afterCheck = func() { server.requests.End(idA, "") }

	within(t, "an end after the check", server.open(client), identity.ErrAFSignInEnded)
}

// A request whose body hasn't arrived ends with its sign-in too.
func TestSlowBodyEnds(t *testing.T) {
	t.Parallel()

	server := listen(t)
	client := server.signIn(idA)
	body, writer := io.Pipe()

	t.Cleanup(func() { _ = writer.Close() })

	var deleted time.Time

	server.afterCheck = func() {
		go func() {
			// After the check has returned, the server reads the body.
			time.Sleep(100 * time.Millisecond)

			deleted = time.Now()

			server.delete(idA)
		}()
	}

	got, _ := server.ask(client, whoami, body)
	if took := time.Since(deleted); took > time.Second || got != "400 InvalidRequest" {
		t.Errorf("%s after %s", got, took)
	}
}

// A logout whose sign-in ends while it runs gets the answer that says so, and not a
// failure of the server.
func TestLogoutEndedMeanwhile(t *testing.T) {
	t.Parallel()

	server := listen(t)
	client := server.signIn(idA)
	server.beforeLogout = func() { server.requests.End(idA, "") }

	server.expect(client, session, notSignedIn)
}
