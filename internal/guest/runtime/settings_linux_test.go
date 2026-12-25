// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/containerd/containerd/v2/pkg/oci"
	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/dns"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

// Each boot has a folder of its own.
func TestCertificateFile(t *testing.T) {
	t.Parallel()

	mode := func(name string) os.FileMode {
		info, err := os.Stat(name)
		if err != nil || info == nil {
			panic(err) // nilaway doesn't see that t.Fatal ends the test
		}

		return info.Mode()
	}

	for _, certificate := range []string{"first boot", "second boot"} {
		folder := t.TempDir()
		parent := filepath.Join(folder, "ca")
		name := filepath.Join(parent, "afakt.pem")

		write := func(text *string) error {
			return writeFile(folder, guestconn.CACertificatePath, text)
		}

		err := errors.Join(write(new("a failed call")), write(&certificate))
		if err != nil {
			t.Fatal(err)
		}

		data, _ := os.ReadFile(filepath.Clean(name))
		if string(data) != certificate || mode(name) != 0o444 || mode(parent) != os.ModeDir|0o755 {
			t.Errorf("%q with %v in %v", data, mode(name), mode(parent))
		}

		err = write(nil)
		if left, _ := os.ReadDir(folder); err != nil || len(left) != 0 {
			t.Error("without a certificate:", left, err)
		}
	}
}

// A certificate that's only there in part doesn't stay. The files behind the
// links refuse the write, and the change of the mode, also for root.
func TestCertificateCutOff(t *testing.T) {
	t.Parallel()

	for target, want := range map[string]error{
		"/dev/full": syscall.ENOSPC, "/proc/self/comm": syscall.EPERM,
	} {
		parent := filepath.Join(t.TempDir(), "ca")
		name := filepath.Join(parent, "afakt.pem")
		err := errors.Join(os.Mkdir(parent, 0o700), os.Symlink(target, name))

		failed := fillFile(parent, name, "a")
		_, gone := os.Lstat(parent)

		if err != nil || !errors.Is(failed, want) || !errors.Is(gone, os.ErrNotExist) {
			t.Error(target, err, failed, gone)
		}
	}
}

// Only a guest has ownFolder, so the write fails here.
func TestCertificateNotWritten(t *testing.T) {
	t.Parallel()

	subject, daemon, _ := workload(t)
	params := strings.Replace(held, "{", `{"ca_certificate":"a",`, 1)
	_, failed := call(t, subject.ContainerCreate, params)
	_, start := call(t, subject.ContainerStart, `{"name":"main"}`)

	if !strings.HasPrefix(failed, "write "+ownFolder+"/ca/afakt.pem: ") ||
		daemon.spec != "" || start != "no_such_container" {
		t.Error("got", failed, daemon.spec, start)
	}
}

// The text names what the name server gets and nothing else, also after a text
// with other names. Everyone may read it, and nobody may write it.
func TestNetworkStatement(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	hosts := rapid.SliceOfNDistinct(
		rapid.StringMatching(`[a-z0-9]{1,8}(\.[a-z0-9]{1,8}){1,3}`), 0, 64, rapid.ID[string],
	)

	rapid.Check(t, func(run *rapid.T) {
		names := hosts.Draw(run, "names")
		_, refused := dns.NewTable(names)

		err := writeFile(folder, guestconn.NetworkStatementPath, new(networkStatement(names)))
		if err != nil || refused != nil {
			run.Fatal(err, refused)
		}

		checkStatement(run, filepath.Join(folder, "info", "network.md"), names)
	})
}

func checkStatement(run *rapid.T, name string, names []string) {
	const (
		first = "afakt closed this workload's network on purpose. This isn't a fault.\n"
		none  = "\nPrograms here can't reach any other computer: "
	)

	data, err := os.ReadFile(filepath.Clean(name))
	text := string(data)
	dotted := regexp.MustCompile(`[a-z0-9_-]+(\.[a-z0-9_-]+)+`)

	if got := dotted.FindAllString(text, -1); err != nil || !slices.Equal(got, names) {
		run.Errorf("%v: the text names %q, and not %q", err, got, names)
	}

	if !strings.HasPrefix(text, first) || !strings.HasSuffix(text, ".\n") ||
		strings.Contains(text, none) != (len(names) == 0) {
		run.Errorf("with %d names, the text is %q", len(names), text)
	}

	file, err := os.Stat(name)
	around, errAround := os.Stat(filepath.Dir(name))

	if err != nil || errAround != nil ||
		file.Mode() != 0o444 || around.Mode() != os.ModeDir|0o755 {
		run.Errorf("%v, %v: the modes aren't 0444 in 0755", err, errAround)
	}
}

// As above, only a guest has ownFolder.
func TestNetworkStatementNotWritten(t *testing.T) {
	t.Parallel()

	err := WriteNetworkStatement([]string{"llm.afakt.internal"})
	if err == nil || !strings.HasPrefix(err.Error(), "write "+ownFolder+"/info/network.md: ") {
		t.Error("got", err)
	}
}

// Each name is there once, with the value of the last source that has it.
func TestEnvironment(t *testing.T) {
	t.Parallel()

	host, _ := os.Hostname()
	image := `["PATH=/bin","A=1","A=2","B=image","HOME=/image","HOSTNAME=image"]`

	for _, test := range []struct{ env, command, main, exec string }{
		{
			`[]`, `[]`,
			"PATH=/bin A=2 B=image HOME=/home/run HOSTNAME=" + host,
			"PATH=/bin A=2 B=image HOME=/home/run HOSTNAME=" + host,
		},
		{
			`["B=","HOME=/own","HOSTNAME=own","C=1","C=2"]`,
			`["A=","C=3","D=1","HOME=/exec","D=2"]`,
			"PATH=/bin A=2 B= HOME=/own HOSTNAME=own C=2",
			"PATH=/bin A= B= HOME=/exec HOSTNAME=own C=3 D=2",
		},
	} {
		subject, daemon, _ := workload(t)
		served := make(chan string, 1)
		subject.Logs = t.TempDir()
		subject.Serve = func(_ string, _ guestv1.ExecTunnel, task *hostconn.Task) error {
			served <- collect(t, task)

			return nil
		}

		params := strings.Replace(command, `["HOME=/image"]`, image, 1)
		params = strings.Replace(params, `["A=spec"]`, test.env, 1)
		_, created := call(t, subject.ContainerCreate, params)
		_, started := call(t, subject.ContainerStart, `{"name":"main"}`)
		params = fmt.Sprintf(request, "a", "exit 0")
		params = strings.Replace(params, `]}`, `],"env":`+test.command+`}`, 1)
		_, executed := call(t, subject.Exec, params)

		if created+started+executed != "<nil><nil><nil>" {
			t.Fatal(created, started, executed)
		}

		<-served

		var spec oci.Spec

		err := json.Unmarshal([]byte(daemon.spec), &spec)
		if err != nil {
			t.Fatal(err)
		}

		main, exec := strings.Join(spec.Process.Env, " "), strings.Join(daemon.described.Env, " ")
		if main != test.main || exec != test.exec {
			t.Errorf("process 1 has %s, and the command %s", main, exec)
		}
	}
}
