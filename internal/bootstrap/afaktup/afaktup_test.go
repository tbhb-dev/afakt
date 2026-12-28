// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"net/http"
	"path/filepath"
	"reflect"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/bundlefetch"
	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasefeed"
	"go.tbhb.dev/afakt/internal/app/update"
	"go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
)

const published = "https://releases.tbhb.dev/afakt"

type silent struct{ update.Notices }

// connected is what New returns for a source that has a list, without the clock.
func connected(folders programs.Folders, path string, source afaktup.Source) update.Updater {
	state := filepath.Join(folders.Root, "state")
	if source.Verifier == nil {
		source.Verifier = releasebundle.New(filepath.Join(state, "sigstore"))
	}

	return update.Updater{
		Releases: releasefeed.Feed{
			Folder: filepath.Join(state, "releases"),
			List:   source.List, Root: source.Root, Transport: source.Transport,
		},
		Bundles: bundlefetch.Fetcher{Transport: source.Transport}, Verifier: source.Verifier,
		Installation: installation.New(folders, host.Driver{}),
		State:        installation.RecordFile(filepath.Join(state, "last-run.json")),
		Notices:      silent{nil}, Platform: host.Driver{}.Platform(), Path: path,
		Schedule: nil, Now: nil, Limit: nil,
	}
}

func checkSchedule(t *testing.T, updater update.Updater, folders programs.Folders) {
	t.Helper()

	schedule, ok := updater.Schedule.(installation.Schedule)
	if !ok || schedule.Services == nil || !reflect.DeepEqual(
		schedule.Installation, installation.New(folders, host.Driver{}),
	) {
		t.Errorf("got the schedule %+v", updater.Schedule)
	}
}

// TestPublished checks what New connects, without the network and without a write.
func TestPublished(t *testing.T) {
	t.Parallel()

	home, path := t.TempDir(), "/a/path:/of/its/own"
	environment := func(name string) (string, bool) {
		if name == "PATH" {
			return path, true
		}

		return home, name == "HOME"
	}

	folders, err := host.Driver{}.Folders(environment)
	if err != nil {
		t.Fatal(err)
	}

	other := releasebundle.New("elsewhere")
	_, root := releasefeed.Published()
	whole := afaktup.Source{
		List: "l", Root: []byte("x"), Transport: http.DefaultTransport, Verifier: other,
	}

	for name, test := range map[string]struct {
		source, want afaktup.Source
	}{
		"empty": {
			afaktup.Source{List: "", Root: nil, Transport: nil, Verifier: nil},
			afaktup.Source{List: published, Root: root, Transport: nil, Verifier: nil},
		},
		"no list": {
			afaktup.Source{
				List: "", Root: []byte("x"), Transport: http.DefaultTransport, Verifier: other,
			},
			afaktup.Source{List: published, Root: root, Transport: nil, Verifier: nil},
		},
		"another list": {whole, whole},
		"another list without a verifier": {
			afaktup.Source{List: "l", Root: nil, Transport: nil, Verifier: nil},
			afaktup.Source{List: "l", Root: nil, Transport: nil, Verifier: nil},
		},
	} {
		updater, err := afaktup.New(test.source, environment, silent{nil}, nil)
		if err != nil {
			t.Fatal(err)
		}

		if updater.Now == nil {
			t.Errorf("%s: no clock", name)
		}

		checkSchedule(t, updater, folders)

		// Nothing can compare a function, and the driver of macOS has one.
		updater.Now, updater.Schedule = nil, nil

		want := connected(folders, path, test.want)
		if !reflect.DeepEqual(updater, want) {
			t.Errorf("%s: got %+v, want %+v", name, updater, want)
		}
	}
}
