// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/domain"
)

const (
	forgeAddress = "https://forge.test"
	plainAddress = "http://forge.test"
)

func TestParseAddress(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 254)

	for address, want := range map[string]string{
		forgeAddress: forgeAddress, "HTTPS://Forge.TEST:443/": forgeAddress,
		"https://forge.test:0443": forgeAddress, "https://forge.test:": forgeAddress,
		"https://192.0.2.1:08443": "https://192.0.2.1:8443", "https://[0:0::A]/": "https://[::a]",
		"": "", plainAddress: "", "forge.test": "", "https:forge.test": "", "https://": "",
		"https://user@forge.test": "", "https://forge.test/owner": "", "https://forge.test//": "",
		"https://forge.test?": "", "https://forge.test#": "", "https://forge.test.": "",
		"https://" + long: "", "https://\u212Aorge.test": "", "https://[2001:db8::1%25en0]": "",
		"https://forge.test:0": "", "https://forge.test:65536": "", "https://forge.test:%": "",
		"https://forge.test:99999999999999999999": "",
	} {
		got, err := domain.ParseAddress(address)
		if got != want || errors.Is(err, forge.ErrInvalid) != (want == "") {
			t.Errorf("ParseAddress(%q) = %q, %v, want %q", address, got, err, want)
		}
	}
}

// Each spelling of one address has the same result, so a forge has one connection.
func TestParseAddressSpellings(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		host := rapid.StringMatching(`[a-z]{1,8}[.][a-z]{2,3}`).Draw(run, "host")
		port := rapid.SampledFrom([]string{"", ":8443"}).Draw(run, "port")
		spelled := rapid.SampledFrom([]string{host, strings.ToUpper(host)}).Draw(run, "case")

		if port == "" {
			spelled += rapid.SampledFrom([]string{"", ":443"}).Draw(run, "default port")
		}

		spelled += port + rapid.SampledFrom([]string{"", "/"}).Draw(run, "slash")

		got, err := domain.ParseAddress("https://" + spelled)
		if err != nil || got != "https://"+host+port {
			run.Fatalf("ParseAddress(%q) = %q, %v", spelled, got, err)
		}
	})
}

func FuzzParseAddress(f *testing.F) {
	f.Fuzz(func(t *testing.T, address string) {
		got, err := domain.ParseAddress(address)
		if err != nil {
			if got != "" || !errors.Is(err, forge.ErrInvalid) {
				t.Fatalf("refused %q with %q, %v", address, got, err)
			}

			return
		}

		again, err := domain.ParseAddress(got)
		if err != nil || again != got || got != strings.ToLower(got) ||
			strings.HasSuffix(got, "/") {
			t.Fatalf("%q gave %q, which gave %q, %v", address, got, again, err)
		}
	})
}
