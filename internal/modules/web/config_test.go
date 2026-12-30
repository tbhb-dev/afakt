// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package web_test

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"go.tbhb.dev/afakt/internal/modules/web"
)

// The new tree can't import internal/config, so the test reads the present defaults
// from its source.
func TestDefaultConfig(t *testing.T) {
	t.Parallel()

	source, err := os.ReadFile("../../config/config.go")
	if err != nil {
		t.Fatal(err)
	}

	config := web.DefaultConfig()

	for _, line := range []string{
		`WebOrigin:\s+` + regexp.QuoteMeta(strconv.Quote(config.Origin)) + `,`,
		`WebAddresses:\s+` + regexp.QuoteMeta(fmt.Sprintf("%#v", config.Addresses)) + `,`,
		`WebPort:\s+webPort,`,
		`\swebPort\s+= ` + strconv.Itoa(int(config.Port)) + `\s`,
	} {
		if !regexp.MustCompile(line).Match(source) {
			t.Errorf("internal/config/config.go has no %s", line)
		}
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
