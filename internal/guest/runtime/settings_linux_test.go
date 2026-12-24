// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/containerd/containerd/v2/pkg/oci"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

// Each boot has a folder of its own.
func TestCertificateFile(t *testing.T) {
	t.Parallel()

	for _, certificate := range []string{"first boot", "second boot"} {
		folder := t.TempDir()
		name := filepath.Join(folder, "ca", "afakt.pem")

		for _, written := range []string{"a call that failed", certificate} {
			err := writeCertificate(folder, &written)
			if err != nil {
				t.Fatal(err)
			}
		}

		data, readErr := os.ReadFile(filepath.Clean(name))
		file, fileErr := os.Stat(name)
		parent, parentErr := os.Stat(filepath.Dir(name))

		err := errors.Join(readErr, fileErr, parentErr)
		if err != nil || file == nil || parent == nil {
			panic(err) // nilaway doesn't see that t.Fatal ends the test
		}

		if string(data) != certificate || file.Mode() != 0o444 || parent.Mode() != os.ModeDir|0o755 {
			t.Errorf("%q with %v in %v", data, file.Mode(), parent.Mode())
		}

		err = writeCertificate(folder, nil)
		if left, _ := os.ReadDir(folder); err != nil || len(left) != 0 {
			t.Error("without a certificate:", left, err)
		}
	}
}

// Only a guest has ownFolder, so the write fails here.
func TestCertificateNotWritten(t *testing.T) {
	t.Parallel()

	subject, daemon, _ := workload(t)
	_, failed := call(t, subject.ContainerCreate, strings.Replace(held, "{", `{"ca_certificate":"a",`, 1))
	_, start := call(t, subject.ContainerStart, `{"name":"main"}`)

	if !strings.HasPrefix(failed, "write "+ownFolder+"/ca/afakt.pem: ") ||
		daemon.spec != "" || start != "no_such_container" {
		t.Error("got", failed, daemon.spec, start)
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
			`["B=","HOME=/own","HOSTNAME=own","C=1","C=2"]`, `["A=","C=3","D=1","HOME=/exec","D=2"]`,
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
		_, created := call(t, subject.ContainerCreate, strings.Replace(params, `["A=spec"]`, test.env, 1))
		_, started := call(t, subject.ContainerStart, `{"name":"main"}`)
		params = strings.Replace(fmt.Sprintf(request, "a", "exit 0"), `]}`, `],"env":`+test.command+`}`, 1)
		_, executed := call(t, subject.Exec, params)

		if !slices.Equal([]string{created, started, executed}, []string{"<nil>", "<nil>", "<nil>"}) {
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
