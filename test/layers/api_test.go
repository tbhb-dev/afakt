// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package layers_test

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"
)

// Each API with paths has a package for its server and one for its client.
func TestAPIPackages(t *testing.T) {
	t.Parallel()

	missing, err := withoutPackages(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}

	for _, problem := range missing {
		t.Error(problem)
	}
}

// guestAPI is the one API whose client isn't in the SDK, because only the workload proxy calls it.
const guestAPI = "guest"

// withoutPackages returns what a folder of api/ with paths lacks, by rule M49 of RFC 0018.
func withoutPackages(repository fs.FS) ([]string, error) {
	indexes, err := fs.Glob(repository, "api/*/v*/index.yaml")
	if err != nil || len(indexes) == 0 {
		return nil, fmt.Errorf("%w: no api/*/v*/index.yaml: %w", errMissing, err)
	}

	var missing []string

	for _, index := range indexes {
		needed, err := neededPackages(repository, index)
		if err != nil {
			return nil, err
		}

		for _, folder := range needed {
			found, err := hasPackage(repository, folder)
			if err != nil {
				return nil, err
			}

			if !found {
				missing = append(
					missing,
					fmt.Sprintf("%s has paths, so %s needs the package %s. %s",
						path.Dir(index), folder, path.Base(folder), where),
				)
			}
		}
	}

	slices.Sort(missing)

	return missing, nil
}

// neededPackages returns the folders of the packages of an API, which none has without paths.
func neededPackages(repository fs.FS, index string) ([]string, error) {
	var document struct {
		Paths map[string]any `yaml:"paths"`
	}

	data, err := fs.ReadFile(repository, index)
	if err == nil {
		err = yaml.Unmarshal(data, &document)
	}

	if err != nil {
		return nil, fmt.Errorf("read %s: %w", index, err)
	}

	name := strings.Split(index, "/")[1]

	switch {
	case len(document.Paths) == 0:
		return nil, nil
	case name == guestAPI:
		return []string{"internal/httpapi/" + name, "internal/guestclient"}, nil
	default:
		return []string{"internal/httpapi/" + name, "sdk/go/" + name}, nil
	}
}

// hasPackage says whether a folder has a Go file of the package with its name, other than a test.
func hasPackage(repository fs.FS, folder string) (bool, error) {
	files, err := fs.Glob(repository, folder+"/*.go")
	if err != nil {
		return false, fmt.Errorf("list %s: %w", folder, err)
	}

	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, err := parse(repository, name)
		if err != nil {
			return false, err
		}

		if file.code.Name.Name == path.Base(folder) {
			return true, nil
		}
	}

	return false, nil
}

// Each planted repository has one API, which lacks the packages that want names.
func TestAPIPackagesPlanted(t *testing.T) {
	t.Parallel()

	const (
		routes      = "paths: {/api/v1/g: {$ref: ./paths/g.yaml}}"
		server      = "internal/httpapi/g/gen.go"
		client      = "sdk/go/g/gen.go"
		noServer    = "internal/httpapi/g"
		noClient    = "sdk/go/g"
		guestServer = "internal/httpapi/guest/gen.go"
	)

	for _, test := range []struct {
		api, index string
		files      []string
		want       []string
	}{
		{"g", routes, []string{server, client}, nil},
		{"g", "paths: {}", nil, nil},
		{"g", routes, nil, []string{noServer, noClient}},
		{"g", routes, []string{server}, []string{noClient}},
		{"g", routes, []string{client}, []string{noServer}},
		{"g", routes, []string{server, "sdk/go/g/gen_test.go"}, []string{noClient}},
		{guestAPI, routes, []string{guestServer, "sdk/go/guest/gen.go"}, []string{"internal/guestclient"}},
		{guestAPI, routes, []string{guestServer, "internal/guestclient/client.go"}, nil},
	} {
		repository := fstest.MapFS{"api/" + test.api + "/v1/index.yaml": goFile(test.index)}
		for _, file := range test.files {
			repository[file] = goFile("package " + path.Base(path.Dir(file)) + "\n")
		}

		missing, err := withoutPackages(repository)
		if err != nil {
			t.Fatal(err)
		}

		got := make([]string, len(missing))
		for i, problem := range missing {
			_, rest, _ := strings.Cut(problem, "so ")
			got[i], _, _ = strings.Cut(rest, " needs")
		}

		if !slices.Equal(got, test.want) {
			t.Errorf("%s with %q: got %q, want %q", test.api, test.files, got, test.want)
		}
	}
}
