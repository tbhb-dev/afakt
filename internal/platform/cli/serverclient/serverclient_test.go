// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverclient_test

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/shell/shelltest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	testProgram  = "af-next"
	socketOption = "--" + serverclient.SocketFlag
)

// The socket has no default, and comes from the flag before the variable.
func TestSocket(t *testing.T) {
	t.Parallel()

	const relative, refused = "server.sock", "socket-not-absolute"

	// Windows wants a drive in an absolute path.
	absolute := filepath.VolumeName(t.TempDir()) + filepath.FromSlash("/run/server.sock")

	for _, test := range []struct{ flag, variable, code string }{
		{"", "", "socket-required"},
		{relative, "", refused},
		{"", relative, refused},
		{relative, absolute, refused},
		{absolute, relative, ""},
		{"", absolute, ""},
	} {
		var process cli.Process

		process.LookupEnv = func(key string) (string, bool) {
			return test.variable, key == serverclient.SocketVariable && test.variable != ""
		}

		flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
		serverclient.AddFlags(flags)

		if test.flag != "" {
			err := flags.Set(serverclient.SocketFlag, test.flag)
			if err != nil {
				t.Fatal(err)
			}
		}

		session := serverclient.New(process, flags)
		if test.flag != "" || test.variable != "" {
			session.UseRemote(func() (sdk.Config, error) {
				panic("a socket must take precedence over the saved sign-in")
			})
		}

		_, err := session.Client()
		if code, _ := cli.ErrorCode(err); code != test.code || (err != nil) != (test.code != "") {
			t.Errorf("--socket %q and %q: %v", test.flag, test.variable, err)
		}
	}
}

// The start of each recommended command runs the program against the same server when a
// person pastes it. Nothing connects, so this runs on Windows too.
func TestInvocation(t *testing.T) {
	t.Parallel()

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }
	process.Program = testProgram

	// A shell has to get the socket as one word.
	socket := filepath.Join(t.TempDir(), "afakt it's $HOME", "server.sock")
	flags := pflag.NewFlagSet(testProgram, pflag.ContinueOnError)
	serverclient.AddFlags(flags)

	err := flags.Set(serverclient.SocketFlag, socket)
	if err != nil {
		t.Fatal(err)
	}

	line := serverclient.New(process, flags).Invocation()

	out, err := shelltest.Read(t.Context(), testProgram, line).Output()
	if err != nil {
		t.Fatalf("a shell can't read %q: %v", line, err)
	}

	words := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if words[0] != testProgram || !slices.Equal(words[1:], []string{socketOption, socket}) {
		t.Errorf("%s: a shell reads %q", line, words)
	}
}

// A program beside the running one is named by its path, and one that isn't there by its
// bare name.
func TestSiblingInvocation(t *testing.T) {
	t.Parallel()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	self, err = filepath.EvalSymlinks(self)
	if err != nil {
		t.Fatal(err)
	}

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	flags := pflag.NewFlagSet(testProgram, pflag.ContinueOnError)
	serverclient.AddFlags(flags)
	session := serverclient.New(process, flags)

	// Find adds the suffix of a Windows program itself.
	name := strings.TrimSuffix(filepath.Base(self), ".exe")
	if got, want := session.SiblingInvocation(name), session.InvocationFor(self); got != want {
		t.Errorf("beside: got %s, want %s", got, want)
	}

	const missing = "no-such-program"
	if got := session.SiblingInvocation(missing); got != missing {
		t.Errorf("missing: got %s", got)
	}
}

// A request can hold a secret, so it goes only to a process of the same user.
func TestSameUser(t *testing.T) {
	t.Parallel()

	if !callerstest.Named {
		t.Skip("tbhb-dev/afakt#2500: the client refuses every server on Windows")
	}

	folder, err := testutil.ShortFolder("afakt")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", filepath.Join(folder, "s"))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = listener.Close() })

	at := &net.UnixAddr{Name: listener.Addr().String(), Net: "unix"}

	conn, err := net.DialUnix(at.Net, nil, at)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = conn.Close() })

	err = serverclient.SameUser(conn)
	if err != nil {
		t.Errorf("refused a socket of the same user: %v", err)
	}
}

// A bad sign-in is read once. Its error wins over any address it returned.
func TestRemoteSelection(t *testing.T) {
	t.Parallel()

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }
	process.Program = testProgram

	flags := pflag.NewFlagSet(testProgram, pflag.ContinueOnError)
	serverclient.AddFlags(flags)

	session := serverclient.New(process, flags)
	reads := 0

	session.UseRemote(func() (sdk.Config, error) {
		reads++

		return sdk.Config{
			Address: "https://af.example.test", Socket: "", CheckPeer: nil,
			Timeout: 0, MaxAnswer: 0,
		}, os.ErrPermission
	})

	if line := session.Invocation(); line != testProgram || reads != 0 {
		t.Errorf("invocation %q, sign-in reads %d", line, reads)
	}

	for range 2 {
		_, err := session.Client()
		if !errors.Is(err, os.ErrPermission) {
			t.Errorf("client: %v, want %v", err, os.ErrPermission)
		}
	}

	if reads != 1 {
		t.Errorf("read sign-in %d times, want 1", reads)
	}
}
