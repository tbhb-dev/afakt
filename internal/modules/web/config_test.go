// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package web_test

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"go.tbhb.dev/afakt/internal/modules/web"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// The new tree can't import internal/config, so the test reads the present defaults
// from its source.
func TestDefaultConfig(t *testing.T) {
	t.Parallel()

	path := "../../config/config.go"
	// Windows can have a list of the runfiles in place of their folders.
	if os.Getenv("RUNFILES_MANIFEST_FILE") != "" {
		path = testutil.Runfile(t, "internal/config/config.go")
	}

	source, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}

	config := web.DefaultConfig()

	for _, line := range []string{
		`WebOrigin:\s+` + regexp.QuoteMeta(strconv.Quote(config.Origin)) + `,`,
		`WebAddresses:\s+` + regexp.QuoteMeta(fmt.Sprintf("%#v", config.Addresses)) + `,`,
		`WebPort:\s+webPort,`,
	} {
		if !regexp.MustCompile(line).Match(source) {
			t.Errorf("internal/config/config.go has no %s", line)
		}
	}

	match := regexp.MustCompile(`\swebPort\s+=\s+(\d+)\s`).FindSubmatch(source)
	if match == nil {
		t.Fatal("internal/config/config.go has no webPort constant")
	}

	if string(match[1]) == strconv.Itoa(int(config.Port)) {
		t.Errorf("web.DefaultConfig().Port = %d, must differ from present webPort %s",
			config.Port, match[1])
	}
}

func TestConfigKeys(t *testing.T) {
	t.Parallel()

	data, err := toml.Marshal(web.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	var table map[string]any

	err = toml.Unmarshal(data, &table)
	if err != nil {
		t.Fatal(err)
	}

	keys := slices.Sorted(maps.Keys(table))
	if !slices.Equal(keys, []string{"addresses", "origin", "port"}) {
		t.Error("the keys are", keys)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	check := func(origin, want string, addresses ...string) {
		t.Helper()

		err := web.Config{Origin: origin, Addresses: addresses, Port: 8082}.Validate()
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%q at %q: got %v, want %q", origin, addresses, err, want)
		}
	}

	good := "http://afakt.localhost:8082 https://a.example http://a:443 http://[::1]:8082"
	for origin := range strings.FieldsSeq(good) {
		check(origin, "", "127.0.0.1", "::1")
	}

	bad := "ftp://a a.example http:// http://a/ http://u@a http://a?x http://a: " +
		"http://A.example http://a:80 https://a:443 http://a:08 http://a:65536 http://a:0 " +
		"http://[::1 %"
	for origin := range strings.FieldsSeq(bad) {
		check(origin, "web.origin", "127.0.0.1")
	}

	for _, address := range []string{"localhost", "", "127.0.0.1:8082", "[::1]"} {
		check("https://a", fmt.Sprintf("web.addresses %q", address), "127.0.0.1", address)
	}

	// Whether the server can listen on an address isn't this check's job.
	check("https://a", "", "0.0.0.0", "203.0.113.7")
	check("https://a", "web.addresses is empty")
	check("", "", "localhost") // Without an origin, nothing listens.
	check("", "")
}
