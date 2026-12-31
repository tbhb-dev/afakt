// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets_test

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// accessList returns a folder's access list, as Windows writes one.
func accessList(t *testing.T, path string) string {
	t.Helper()

	found, err := windows.GetNamedSecurityInfo(
		path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		t.Fatal(err)

		return ""
	}

	return found.String()
}

// account returns this account as Windows writes it at the end of a rule, which for some
// accounts is an alias, such as LA.
func account(t *testing.T) string {
	t.Helper()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)

		return ""
	}

	own, err := windows.SecurityDescriptorFromString("D:(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)

		return ""
	}

	rule := own.String()

	return rule[strings.LastIndex(rule, ";;;"):]
}

// setList gives a folder another access list.
func setList(t *testing.T, path, sddl string, protection windows.SECURITY_INFORMATION) {
	t.Helper()

	made, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)

		return
	}

	list, _, err := made.DACL()
	check(t, err)
	check(t, windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|protection, nil, nil, list, nil))
}

// The list is this user, SYSTEM and Administrators, what's made inside inherits it, nothing
// comes from above, and no app package is on it.
func TestNewFolder(t *testing.T) {
	t.Chdir(t.TempDir())
	check(t, folders.PrepareDirectory(`new\folder\`))

	got := accessList(t, `new\folder`)
	rules := []string{"(A;OICI;FA;;;SY)", "(A;OICI;FA;;;BA)", "(A;OICI;FA" + account(t)}

	if strings.Count(got, "(") != len(rules) || !strings.HasPrefix(got, "D:P") {
		t.Errorf("the folder's list is %s", got)
	}

	for _, rule := range rules {
		if !strings.Contains(got, rule) {
			t.Errorf("the folder's list is %s, without %s", got, rule)
		}
	}

	// A second start finds the folder in place, and accepts it.
	check(t, folders.PrepareDirectory(`new\folder`))
	check(t, sockets.CheckFolder(`new\folder`))
}

// Each change of the list fails the check, which names the folder and changes nothing.
func TestOtherList(t *testing.T) {
	t.Chdir(t.TempDir())

	all := "(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA" + account(t)

	const protected = windows.PROTECTED_DACL_SECURITY_INFORMATION

	for name, change := range map[string]struct {
		sddl       string
		protection windows.SECURITY_INFORMATION
	}{
		"one-more":  {"D:P" + all + "(A;OICI;GR;;;WD)", protected},
		"packages":  {"D:P" + all + "(A;OICI;FA;;;AC)", protected},
		"one-less":  {"D:P(A;OICI;FA;;;SY)(A;OICI;FA" + account(t), protected},
		"rights":    {"D:P(A;OICI;FA;;;SY)(A;OICI;FR;;;BA)(A;OICI;FA" + account(t), protected},
		"inherits":  {"D:" + all, windows.UNPROTECTED_DACL_SECURITY_INFORMATION},
		"for-files": {"D:P(A;OI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA" + account(t), protected},
	} {
		check(t, folders.PrepareDirectory(name))
		setList(t, name, change.sddl, change.protection)

		before := accessList(t, name)

		err := sockets.CheckFolder(name)
		if !errors.Is(err, files.ErrNotPrivate) || !strings.Contains(err.Error(), name) {
			t.Errorf("%s with %s: %v", name, before, err)
		}

		check(t, folders.PrepareDirectory(name))

		if after := accessList(t, name); after != before {
			t.Errorf("%s: the list changed from %s to %s", name, before, after)
		}
	}
}

// A folder that somebody else made, a file, a link and a missing folder all fail.
func TestOtherFolder(t *testing.T) {
	t.Chdir(t.TempDir())
	check(t, os.Mkdir("plain", 0o700))
	check(t, os.WriteFile("file", nil, 0o600))
	check(t, folders.PrepareDirectory("private"))

	refused := []string{"plain", "file", "missing"}

	err := os.Symlink("private", "link")
	if err == nil {
		refused = append(refused, "link")
	} else {
		t.Logf("this account can't make links: %v", err)
	}

	for _, path := range refused {
		if sockets.CheckFolder(path) == nil {
			t.Errorf("%s passes", path)
		}
	}
}

// Safety: a client trusts no socket in a folder that another account can put one into.
func TestOwnerOfOtherFolder(t *testing.T) {
	t.Chdir(t.TempDir()) // The whole path can be too long for a socket.
	check(t, folders.PrepareDirectory("d"))

	listener, err := sockets.Listen(t.Context(), `d\s`)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	check(t, sockets.CheckOwner(`d\s`))
	setList(t, "d", "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA"+account(t)+
		"(A;OICI;FA;;;WD)", windows.PROTECTED_DACL_SECURITY_INFORMATION)

	err = sockets.CheckOwner(`d\s`)
	if !errors.Is(err, os.ErrPermission) || !errors.Is(err, files.ErrNotPrivate) {
		t.Errorf("a socket in a folder that everyone writes: %v", err)
	}
}

// Both ends of a connection count as this user, and one that's closed or over TCP doesn't.
func TestSockets(t *testing.T) {
	t.Chdir(t.TempDir()) // The whole path can be too long for a socket.
	check(t, folders.PrepareDirectory("d"))

	const path = `d\s`

	listener, err := sockets.Listen(t.Context(), path)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = listener.Close() }()

	client, err := sockets.Dial(t.Context(), path)
	if err != nil {
		t.Fatal(err)

		return
	}

	server, err := listener.Accept()
	if err != nil {
		t.Fatal(err)

		return
	}

	if !sockets.SameUser(client) || !sockets.SameUser(server) || sockets.CheckPeer(client) != nil {
		t.Error("this user isn't at both ends of its own connection")
	}

	check(t, errors.Join(client.Close(), server.Close()))

	if sockets.SameUser(server) || sockets.CheckPeer(client) == nil {
		t.Error("a closed connection has a user")
	}

	tcp, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = tcp.Close() }()

	remote, err := new(net.Dialer).DialContext(t.Context(), "tcp", tcp.Addr().String())
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = remote.Close() }()

	if sockets.SameUser(remote) {
		t.Error("a TCP connection has a user")
	}

	name, err := sockets.Self()
	if err != nil || !strings.HasPrefix(name, "user:") || name == "user:" {
		t.Errorf("this user is %q: %v", name, err)
	}
}

// leave leaves a socket file behind, as a killed program does.
func leave(t *testing.T, path string) {
	t.Helper()

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)

		return
	}

	listener.SetUnlinkOnClose(false)
	check(t, listener.Close())
}

// Safety: only a socket that refuses a connection, in a folder with the list, is replaced.
func TestLeftoverSocket(t *testing.T) {
	t.Chdir(t.TempDir())
	check(t, folders.PrepareDirectory("d"))
	check(t, os.Mkdir("plain", 0o700))

	leave(t, `d\s`)

	first, err := sockets.Listen(t.Context(), `d\s`)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = first.Close() }()

	_, err = sockets.Listen(t.Context(), `d\s`)
	if !errors.Is(err, sockets.ErrInUse) {
		t.Errorf("a second program on the same socket: %v", err)
	}

	leave(t, `plain\s`)
	check(t, os.WriteFile(`d\file`, nil, 0o600))

	for path, want := range map[string]error{
		`plain\s`: sockets.ErrKept, `d\file`: sockets.ErrNotSocket,
	} {
		_, err = sockets.Listen(t.Context(), path)
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", path, err, want)
		}

		_, err = os.Lstat(path)
		check(t, err)
	}

	check(t, first.Close())

	_, err = os.Lstat(`d\s`)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the socket after a normal end: %v", err)
	}
}
