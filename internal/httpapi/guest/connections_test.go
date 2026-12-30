// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
)

// reportsOf opens the guest's reports.
func reportsOf(t *testing.T, session *guestclient.Session) *guestclient.Reports {
	t.Helper()

	reports, err := session.Connections(t.Context())
	if err != nil || reports == nil {
		t.Fatal(err)

		return new(guestclient.Reports)
	}

	return reports
}

// next is the next report of the guest, which must arrive.
func next(t *testing.T, reports *guestclient.Reports) guestclient.Connection {
	t.Helper()

	got, err := reports.Next()
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// take reads exactly the bytes of want.
func take(t *testing.T, from io.Reader, want string) {
	t.Helper()

	got := make([]byte, len(want))

	count, err := io.ReadFull(from, got)
	if err != nil {
		t.Fatalf("read %d of %d bytes: %v", count, len(want), err)
	}

	for index := range len(want) {
		if got[index] != want[index] {
			t.Fatalf(
				"byte %d of %d: got %02x, want %02x",
				index,
				len(want),
				got[index],
				want[index],
			)
		}
	}
}

// ends checks that from ends cleanly.
func ends(t *testing.T, from io.Reader) {
	t.Helper()

	rest, err := io.ReadAll(from)
	if err != nil || len(rest) > 0 {
		t.Fatalf("want a clean end, got %q and %v", rest, err)
	}
}

// send writes data in the background, because a program's pipe takes it only once somebody reads.
func send(to io.Writer, data string) <-chan error {
	done := make(chan error, 1)

	go func() {
		_, err := io.WriteString(to, data)
		done <- err
	}()

	return done
}

// streams are the host's two streams of one connection.
type streams struct {
	output io.ReadCloser
	input  *guestclient.Upload
}

func openStreams(t *testing.T, session *guestclient.Session, connectionID string) streams {
	t.Helper()

	output, err := session.ConnectionOutput(t.Context(), connectionID)
	if err != nil || output == nil {
		t.Fatal(err)
	}

	input, err := session.ConnectionInput(t.Context(), connectionID)
	if err != nil || input == nil {
		t.Fatal(err)
	}

	return streams{output: output, input: input}
}

// connected is a session with one program's connection, whose streams are open.
func connected(t *testing.T) (*guestclient.Session, *fakeGuest, *fakeLink, streams) {
	t.Helper()

	fake := newFake()
	session := joined(t, fake).session

	reports := reportsOf(t, session)

	link := fake.connect("c1", "api.github.com", 443)
	got := next(t, reports)

	if got.Id != "c1" || got.Name != "api.github.com" || got.Port != 443 {
		t.Fatalf("got the report %+v", got)
	}

	return session, fake, link, openStreams(t, session, got.Id)
}

// exchange writes data to one end of a connection and reads it from the other.
func exchange(t *testing.T, writer io.Writer, reader io.Reader, data string) {
	t.Helper()

	sent := send(writer, data)
	take(t, reader, data)

	err := <-sent
	if err != nil {
		t.Fatal(err)
	}
}

// closeInput ends what the program receives, which the program has to see as a clean end.
func closeInput(t *testing.T, link *fakeLink, stream streams) {
	t.Helper()

	closed := make(chan error, 1)
	go func() { closed <- stream.input.CloseWrite() }()

	ends(t, link.got)

	err := <-closed
	if err != nil {
		t.Fatal(err)
	}
}

func programEndsFirst(t *testing.T, link *fakeLink, stream streams) {
	t.Helper()

	_ = link.sending.Close()

	ends(t, stream.output)
	exchange(t, stream.input, link.got, "late")
	closeInput(t, link, stream)
}

func hostEndsFirst(t *testing.T, link *fakeLink, stream streams) {
	t.Helper()

	closeInput(t, link, stream)
	exchange(t, link.sending, stream.output, "late")

	_ = link.sending.Close()

	ends(t, stream.output)
}

// Safety: each direction of a connection ends on its own, and what the other one still sends arrives.
func TestEachDirectionEndsOnItsOwn(t *testing.T) {
	t.Parallel()

	ends := map[string]func(*testing.T, *fakeLink, streams){
		"program ends first": programEndsFirst,
		"host ends first":    hostEndsFirst,
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				_, fake, link, stream := connected(t)

				// More than the initial 64 KiB flow-control window, with non-text bytes.
				exchange(t, link.sending, stream.output, strings.Repeat("\x00\xff", 64<<10))
				exchange(t, stream.input, link.got, strings.Repeat("\xff\x00", 64<<10))
				end(t, link, stream)
				synctest.Wait()

				if got := fake.closedConnections(); len(got) > 0 {
					t.Errorf("a clean end of both directions closed %q", got)
				}
			})
		})
	}
}

// Safety: a connection that the host closes or gives up is never taken for one that ended cleanly.
func TestABrokenConnectionIsReset(t *testing.T) {
	t.Parallel()

	breaks := map[string]func(*testing.T, *guestclient.Session, streams){
		"DELETE": func(t *testing.T, session *guestclient.Session, _ streams) {
			t.Helper()

			answer, err := session.CloseConnectionWithResponse(t.Context(), "c1")
			ok(t, http.StatusNoContent, answer, err)
		},
		"the input is given up": func(t *testing.T, _ *guestclient.Session, stream streams) {
			t.Helper()

			_ = stream.input.Close()
		},
		"the output is given up": func(t *testing.T, _ *guestclient.Session, stream streams) {
			t.Helper()

			_ = stream.output.Close()
		},
	}

	for name, end := range breaks {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				session, fake, link, stream := connected(t)
				exchange(t, link.sending, stream.output, "\x00\xffpartial")
				exchange(t, stream.input, link.got, "\xff\x00partial")

				end(t, session, stream)
				synctest.Wait()

				_, err := link.got.Read(make([]byte, 1))
				if !errors.Is(err, errReset) {
					t.Errorf("want the program's end reset, got %v", err)
				}

				if !slices.Contains(fake.closedConnections(), "c1") {
					t.Error("the guest wasn't told to close the connection")
				}

				_, err = io.ReadAll(stream.output)
				if err == nil && name != "the output is given up" {
					t.Error("the output ended cleanly")
				}
			})
		})
	}
}

// Liveness: once the program's connection has ended, a host that has nothing to send hears of it.
func TestAProgramThatGoesAwayEndsAQuietInput(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		_, _, link, stream := connected(t)

		synctest.Wait()

		link.reset()

		synctest.Wait()

		_, err := stream.input.Write([]byte("x"))
		if err == nil {
			t.Error("the input stayed open")
		}

		_, err = io.ReadAll(stream.output)
		if err == nil {
			t.Error("a reset connection ended its output cleanly")
		}
	})
}

// Liveness: the end of the context ends an upload whose body is quiet.
func TestTheContextEndsAQuietUpload(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session
		link := fake.connect("c1", "example.com", 80)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		input, err := session.ConnectionInput(ctx, "c1")
		if err != nil || input == nil {
			t.Fatal(err)

			return
		}

		_, err = link.got.Read(make([]byte, 1))
		if !errors.Is(err, errReset) {
			t.Errorf("want the program's end reset, got %v", err)
		}

		_, err = input.Write([]byte("x"))
		if err == nil {
			t.Error("the input stayed open")
		}
	})
}

func TestNoSuchConnection(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session := joined(t, newFake()).session

		_, err := session.ConnectionOutput(t.Context(), "gone")
		if status, reason := refused(err); status != 404 || reason != "no_connection" {
			t.Errorf("want no such connection, got %v", err)
		}

		_, err = session.ConnectionInput(t.Context(), "gone")
		if status, _ := refused(err); status != 404 {
			t.Errorf("want no such connection, got %v", err)
		}
	})
}

// Safety: at most 64 connections have their streams open at once, and they don't hold up the other calls.
func TestOnly64ConnectionsAtOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session

		reports := reportsOf(t, session)

		open := make([]streams, 0, 64)

		for index := range 64 {
			id := "c" + strconv.Itoa(index)
			fake.connect(id, "example.com", 80)
			next(t, reports)
			open = append(open, openStreams(t, session, id))
		}

		fake.connect("over", "example.com", 80)

		_, outputErr := session.ConnectionOutput(t.Context(), "over")
		_, inputErr := session.ConnectionInput(t.Context(), "over")

		if !errors.Is(outputErr, guestclient.ErrBusy) || !errors.Is(inputErr, guestclient.ErrBusy) {
			t.Errorf("want a 65th connection refused, got %v and %v", outputErr, inputErr)
		}

		health, err := session.HealthWithResponse(t.Context())
		ok(t, http.StatusOK, health, err)

		_ = open[0].input.Close()
		_ = open[0].output.Close()

		openStreams(t, session, "over")
	})
}

// Safety: a report that isn't of the API's form ends the session.
func TestAHostileReportEndsTheSession(t *testing.T) {
	t.Parallel()

	for name, line := range map[string]string{
		"no name":               `{"id":"c1","port":80}` + "\n",
		"an empty one":          `{"id":"c1","name":"","port":80}` + "\n",
		"a line break":          `{"id":"c1","name":"a\nb","port":80}` + "\n",
		"a zone":                `{"id":"c1","name":"fe80::1%eth0","port":80}` + "\n",
		"port 0":                `{"id":"c1","name":"example.com","port":0}` + "\n",
		"a port":                `{"id":"c1","name":"example.com","port":65536}` + "\n",
		"an id":                 `{"id":"../c","name":"example.com","port":80}` + "\n",
		"a member":              `{"id":"c1","name":"example.com","port":80,"x":1}` + "\n",
		"an interrupted report": `{"id":"c1","name":"example.com"`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				session := hostile(t, map[string]http.HandlerFunc{
					"GET /v1/connections": say(http.StatusOK, line),
				})

				reports := reportsOf(t, session)

				_, err := reports.Next()
				if !errors.Is(err, guestclient.ErrViolation) ||
					!errors.Is(session.Err(), guestclient.ErrViolation) {
					t.Errorf(
						"want a violation at the report and the session, got %v and %v",
						err,
						session.Err(),
					)
				}
			})
		})
	}
}

// Both forms of an address are names, and the end of the guest's stream is the end of the reports.
func TestReportsOfAddressesAndTheirEnd(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session := hostile(t, map[string]http.HandlerFunc{
			"GET /v1/connections": say(
				http.StatusOK,
				`{"id":"a","name":"192.0.2.1","port":80}`+"\n"+`{"id":"b","name":"2001:db8::1","port":80}`+"\n",
			),
		})

		reports := reportsOf(t, session)

		if first, second := next(
			t,
			reports,
		), next(
			t,
			reports,
		); first.Id != "a" ||
			second.Id != "b" {
			t.Errorf("got %+v and %+v", first, second)
		}

		_, err := reports.Next()
		if !errors.Is(err, io.EOF) {
			t.Errorf("want the end of the reports, got %v", err)
		}

		err = reports.Close()
		if err != nil {
			t.Error(err)
		}
	})
}
