// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package integration_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/integration"
)

const (
	forgeAddress  = "https://forge.test"
	fieldExternal = "external ID"
	fieldName     = "name"
	fieldAddress  = "address"
)

func TestParseAddress(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 254)

	for address, want := range map[string]string{
		forgeAddress: forgeAddress, "HTTPS://Forge.TEST:443/": forgeAddress,
		"https://forge.test:0443": forgeAddress, "https://forge.test:": forgeAddress,
		"https://10.0.0.1:08443": "https://10.0.0.1:8443", "https://[0:0::A]/": "https://[::a]",
		"": "", "http://forge.test": "", "forge.test": "", "https:forge.test": "", "https://": "",
		"https://user@forge.test": "", "https://forge.test/owner": "", "https://forge.test//": "",
		"https://forge.test?": "", "https://forge.test#": "", "https://forge.test.": "",
		"https://" + long: "", "https://Korge.test": "", "https://[fe80::1%25en0]": "",
		"https://forge.test:0": "", "https://forge.test:65536": "", "https://forge.test:%": "",
		"https://forge.test:99999999999999999999": "",
	} {
		got, err := integration.ParseAddress(address)
		if got != want || errors.Is(err, integration.ErrInvalid) != (want == "") {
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

		got, err := integration.ParseAddress("https://" + spelled)
		if err != nil || got != "https://"+host+port {
			run.Fatalf("ParseAddress(%q) = %q, %v", spelled, got, err)
		}
	})
}

func FuzzParseAddress(f *testing.F) {
	f.Fuzz(func(t *testing.T, address string) {
		got, err := integration.ParseAddress(address)
		if err != nil {
			if got != "" || !errors.Is(err, integration.ErrInvalid) {
				t.Fatalf("refused %q with %q, %v", address, got, err)
			}

			return
		}

		again, err := integration.ParseAddress(got)
		if err != nil || again != got || got != strings.ToLower(got) ||
			strings.HasSuffix(got, "/") {
			t.Fatalf("%q gave %q, which gave %q, %v", address, got, again, err)
		}
	})
}

func valid() integration.NewRepository {
	var repository integration.NewRepository

	repository.Installation.Forge = integration.Forge{
		Kind:    "forge-2",
		Address: "https://Forge.test:443/",
	}
	repository.Installation.ExternalID, repository.Installation.Account = "0a", "Owner"
	repository.ExternalID, repository.Name = "1296269", "repo"
	repository.Address = "https://FORGE.test/Owner/repo"

	return repository
}

func TestNormalize(t *testing.T) {
	t.Parallel()

	got, err := valid().Normalize()
	if err != nil || got.Installation.Forge.Address != forgeAddress ||
		got.Address != "https://forge.test/Owner/repo" {
		t.Fatalf("Normalize() = %+v, %v", got, err)
	}

	type change = func(n *integration.NewRepository, value string)

	installationID := func(n *integration.NewRepository, v string) { n.Installation.ID = v }
	connectionID := func(n *integration.NewRepository, v string) { n.Installation.ConnectionID = v }
	kind := func(n *integration.NewRepository, v string) { n.Installation.Forge.Kind = v }
	forge := func(n *integration.NewRepository, v string) { n.Installation.Forge.Address = v }
	installation := func(n *integration.NewRepository, v string) { n.Installation.ExternalID = v }
	account := func(n *integration.NewRepository, v string) { n.Installation.Account = v }
	external := func(n *integration.NewRepository, v string) { n.ExternalID = v }
	name := func(n *integration.NewRepository, v string) { n.Name = v }
	address := func(n *integration.NewRepository, v string) { n.Address = v }

	for _, wrong := range []struct {
		field, value string
		set          change
	}{
		{"installation IDs", "installation_x", installationID},
		{"installation IDs", "forge_connection_x", connectionID},
		{"forge kind", "Forge", kind},
		{"forge kind", strings.Repeat("k", 64), kind},
		{"forge address", "http://forge.test", forge},
		{"installation's external ID", "", installation},
		{"account", "", account},
		{fieldExternal, "01296269", external},
		{fieldExternal, "a/b", external},
		{fieldExternal, "a\tb", external},
		{fieldExternal, "é", external},
		{fieldExternal, strings.Repeat("1", 65), external},
		{fieldName, strings.Repeat("n", 256), name},
		{fieldName, "a\x7fb", name},
		{fieldName, "a\xffb", name},
		{fieldAddress, "https://other.test/owner/repo", address},
		{fieldAddress, "https://forge.test/", address},
		{fieldAddress, "forge.test/owner/repo", address},
		{fieldAddress, "https://forge.test/é", address},
		{fieldAddress, "https://forge.test/" + strings.Repeat("r", 2030), address},
	} {
		repository := valid()
		wrong.set(&repository, wrong.value)

		_, err = repository.Normalize()
		if !errors.Is(err, integration.ErrInvalid) ||
			!strings.HasSuffix(err.Error(), ": "+wrong.field) {
			t.Errorf("Normalize() with %q = %v, want the field %q", wrong.value, err, wrong.field)
		}
	}
}

func TestNewID(t *testing.T) {
	t.Parallel()

	got := integration.NewID(integration.ConnectionKind, time.Unix(0, 0), [10]byte{})
	if !strings.HasPrefix(got, "forge_connection_") {
		t.Errorf("NewID() = %q", got)
	}
}

func TestTakenError(t *testing.T) {
	t.Parallel()

	var err error = integration.TakenError{SameProject: true}

	taken, ok := errors.AsType[integration.TakenError](err)
	if !ok || !taken.SameProject || !errors.Is(err, integration.ErrRepositoryTaken) ||
		err.Error() != integration.ErrRepositoryTaken.Error() {
		t.Errorf("TakenError: %+v, %v", taken, err)
	}
}
