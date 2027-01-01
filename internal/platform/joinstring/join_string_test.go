// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package joinstring_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	testPrefix   = "afakt_wt_"
	otherPrefix  = "other_prefix_"
	madeUpJoin   = "made-up-join-value"
	madeUpBundle = `{"spiffe_sequence":1,"keys":["made-up"]}`

	notAnObject  = "JSON object"
	notADomain   = "trustDomain isn't the name"
	notABundle   = "trustBundle isn't"
	anotherParts = "a part that afakt doesn't know"
	noPrefix     = "doesn't start with " + testPrefix
)

func made(address, domain, bundle, token string) joinstring.JoinString {
	return joinstring.JoinString{
		Address: address, TrustDomain: domain, TrustBundle: jsontext.Value(bundle),
		JoinToken: spiffe.NewSecret(token),
	}
}

func validJoinString() joinstring.JoinString {
	return made("https://worker-api.example.com:8443", "prod.example.com",
		madeUpBundle, madeUpJoin)
}

// pasted is the string with this JSON in it.
func pasted(document string) string {
	return testPrefix + base64.RawURLEncoding.EncodeToString([]byte(document))
}

// document joins members, each a name and its JSON value.
func document(members [][2]string) string {
	written := make([]string, len(members))
	for i, member := range members {
		written[i] = fmt.Sprintf("%q:%s", member[0], member[1])
	}

	return "{" + strings.Join(written, ",") + "}"
}

func validMembers() [][2]string {
	return [][2]string{
		{"address", `"https://worker-api.example.com:8443"`},
		{"trustDomain", `"prod.example.com"`},
		{"trustBundle", madeUpBundle},
		{"joinToken", `"` + madeUpJoin + `"`},
	}
}

// refused reports a string that reads, and an error that doesn't say why or that
// has some of the string.
func refused(reporter rapid.TB, text, why string) {
	reporter.Helper()

	read, err := joinstring.Parse(testPrefix, text)

	switch {
	case !errors.Is(err, joinstring.ErrInvalid) || !strings.Contains(err.Error(), why):
		reporter.Errorf("want a refusal for %q, got %v", why, err)
	case read.Address != "" || read.TrustDomain != "" || read.TrustBundle != nil ||
		read.JoinToken.Reveal() != "":
		reporter.Errorf("a refused string gave parts")
	case strings.Contains(err.Error(), madeUpJoin) ||
		(len(text) > 20 && strings.Contains(err.Error(), text[9:20])):
		reporter.Errorf("the error quotes the string: %v", err)
	}
}

func TestJoinStringRoundTrip(t *testing.T) {
	t.Parallel()

	rapid.Check(t, roundTrip)
}

func roundTrip(draw *rapid.T) {
	host := rapid.StringMatching(`[A-Za-z0-9._-]{1,40}|\[[0-9a-f:]{2,30}\]`).Draw(draw, "host")
	port := rapid.StringMatching(`(:[0-9]{1,5})?`).Draw(draw, "port")
	domain := rapid.StringMatching(`[a-z0-9._-]{1,255}`).Draw(draw, "domain")
	key := rapid.StringMatching(`[a-zA-Z0-9<>&é ]{0,40}`).Draw(draw, "key")
	token := rapid.StringN(1, 200, -1).Draw(draw, "token")
	bundle, err := json.Marshal(map[string][]string{"keys": {key}})

	sent := made("https://"+host+port, domain, string(bundle), token)
	text, encodeErr := sent.Encode(testPrefix)
	margin := rapid.SampledFrom([]string{"", " ", "\n", "\r\n\t "}).Draw(draw, "margin")
	read, parseErr := joinstring.Parse(testPrefix, margin+text+margin)

	failed := errors.Join(err, encodeErr, parseErr)
	if failed != nil {
		draw.Fatal(failed)
	}

	var got, want any

	err = errors.Join(json.Unmarshal(read.TrustBundle, &got), json.Unmarshal(bundle, &want))
	same := fmt.Sprint(got) == fmt.Sprint(want) && read.Address == sent.Address &&
		read.TrustDomain == domain && read.JoinToken.Reveal() == token

	if err != nil || !same || !strings.HasPrefix(text, testPrefix) ||
		strings.ContainsFunc(text[len(testPrefix):], notURLSafe) {
		draw.Fatalf("round trip of %d characters changed something: %v", len(text), err)
	}
}

func notURLSafe(r rune) bool {
	return !strings.ContainsRune("-_", r) && (r < '0' || r > 'z')
}

// Each string with a part missing, doubled or renamed fails.
func TestJoinStringNeedsEachPartOnce(t *testing.T) {
	t.Parallel()

	_, err := joinstring.Parse(testPrefix, pasted(document(validMembers())))
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, spoilOnePart)
}

func spoilOnePart(draw *rapid.T) {
	members := validMembers()
	index := rapid.IntRange(0, len(members)-1).Draw(draw, "part")
	name := members[index][0]

	switch rapid.SampledFrom([]string{"missing", "doubled", "renamed", "added"}).Draw(draw, "how") {
	case "missing":
		refused(draw, pasted(document(slices.Delete(members, index, index+1))), "it has no "+name)
	case "doubled":
		refused(draw, pasted(document(append(members, members[index]))), name+" is there twice")
	case "renamed":
		members[index][0] = rapid.String().Filter(isNoPart).Draw(draw, "name")

		// The new name can have any character, so JSON writes it.
		encoded, err := json.Marshal(members[index][0])
		if err != nil {
			draw.Fatal(err)
		}

		rest := document(slices.Delete(slices.Clone(members), index, index+1))
		renamed := strings.Replace(rest, "{", "{"+string(encoded)+":"+members[index][1]+",", 1)
		refused(draw, pasted(renamed), "it has no "+name)
	default:
		refused(draw, pasted(document(append(members, [2]string{name + "2", `1`}))), anotherParts)
	}
}

func isNoPart(name string) bool {
	return !slices.ContainsFunc(validMembers(), func(member [2]string) bool {
		return member[0] == name
	})
}

func badAddresses() []string {
	return []string{
		"", "http://example.com", "example.com:8443", "https://", "https://:8443",
		"https://user@example.com", "https://user:pw@example.com", "https://example.com/",
		"https://example.com/v1", "https://example.com?", "https://example.com?a=b",
		"https://example.com#", "https://example.com#a", "https:example.com",
		"https://exa mple.com", "https://ex\u202eample.com", "https://example.com:port",
		"https://example.com:8443\n", "https://::1",
	}
}

func TestJoinStringRefusals(t *testing.T) {
	t.Parallel()

	with := func(name, value string) string {
		members := validMembers()
		for i := range members {
			if members[i][0] == name {
				members[i][1] = value
			}
		}

		return pasted(document(members))
	}
	valid := pasted(document(validMembers()))
	cases := map[string][2]string{
		"empty":            {"", noPrefix},
		"no prefix":        {strings.TrimPrefix(valid, testPrefix), noPrefix},
		"other prefix":     {otherPrefix + strings.TrimPrefix(valid, testPrefix), noPrefix},
		"padding":          {valid + "=", "base64url"},
		"another alphabet": {testPrefix + "+/+/", "base64url"},
		"not JSON":         {pasted(madeUpJoin), notAnObject},
		"an array":         {pasted(`["` + madeUpJoin + `"]`), notAnObject},
		"null":             {pasted(`null`), "it has no address"},
		"more after it":    {pasted(document(validMembers()) + "{}"), notAnObject},
		"unknown twice":    {pasted(`{"x":1,"x":2}`), notAnObject},
		"doubled below":    {with("trustBundle", `{"a":1,"a":2}`), notAnObject},
		"too long":         {testPrefix + strings.Repeat("A", 16<<10), "longer than 16 KiB"},
		"address too long": {
			with("address", `"https://example.`+strings.Repeat("a", 260)+`"`),
			"address is too long",
		},
		"number":           {with("address", `8443`), "address isn't text"},
		"null domain":      {with("trustDomain", `null`), notADomain},
		"capital domain":   {with("trustDomain", `"Prod.example.com"`), notADomain},
		"escape in domain": {with("trustDomain", `"a\u001b[2K"`), notADomain},
		"token object":     {with("joinToken", `{}`), "joinToken isn't text"},
		"empty token":      {with("joinToken", `""`), "joinToken is empty"},
		"null token":       {with("joinToken", `null`), "joinToken is empty"},
		"null bundle":      {with("trustBundle", `null`), notABundle},
		"empty bundle":     {with("trustBundle", `{}`), notABundle},
		"bundle of text":   {with("trustBundle", `"made-up"`), notABundle},
	}

	for _, address := range badAddresses() {
		quoted, err := json.Marshal(address)
		if err != nil {
			t.Fatal(err)
		}

		cases["address "+address] = [2]string{
			with("address", string(quoted)),
			"address isn't https",
		}
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			refused(t, test[0], test[1])
		})
	}
}

// A string for one purpose is refused when parsed with another prefix, naming what was
// expected, and an empty prefix is refused in both directions.
func TestJoinStringPrefix(t *testing.T) {
	t.Parallel()

	text, err := validJoinString().Encode(otherPrefix)
	if err != nil {
		t.Fatal(err)
	}

	refused(t, text, noPrefix)

	_, err = joinstring.Parse(otherPrefix, text)
	if err != nil {
		t.Errorf("parse with own prefix: %v", err)
	}

	got, err := validJoinString().Encode("")
	if got != "" || !errors.Is(err, joinstring.ErrInvalid) {
		t.Errorf("encode without prefix: %q, %v", got, err)
	}

	_, err = joinstring.Parse("", text)
	if !errors.Is(err, joinstring.ErrInvalid) {
		t.Errorf("parse without prefix: %v", err)
	}
}

func TestValidAddress(t *testing.T) {
	t.Parallel()

	for _, good := range []string{
		"https://worker-api.example.com",
		"https://worker-api.example.com:8443",
		"https://[::1]:8443",
		"https://127.0.0.1:9440",
	} {
		if !joinstring.ValidAddress(good) {
			t.Errorf("ValidAddress(%q) = false, want true", good)
		}
	}

	for _, bad := range append(badAddresses(),
		"https://good.example."+strings.Repeat("a", joinstring.MaxAddressLength)) {
		if joinstring.ValidAddress(bad) {
			t.Errorf("ValidAddress(%q) = true, want false", bad)
		}
	}
}

// The limit is on the string, and both ways keep it.
func TestJoinStringSize(t *testing.T) {
	t.Parallel()

	sized := func(length int) (string, error) {
		sent := validJoinString()
		sent.JoinToken = spiffe.NewSecret(strings.Repeat("t", length))

		return sent.Encode(testPrefix)
	}

	longest := 0

	for length := 11_000; length < 13_000; length++ {
		text, err := sized(length)
		if err != nil {
			break
		}

		longest = len(text)

		_, err = joinstring.Parse(testPrefix, "  "+text+"\n")
		if err != nil {
			t.Fatalf("%d characters: %v", len(text), err)
		}
	}

	_, err := sized(13_000)
	if longest > 16<<10 || longest < 16<<10-2 || !errors.Is(err, joinstring.ErrInvalid) {
		t.Fatalf("longest string has %d characters, then %v", longest, err)
	}

	_, err = made("http://example.com", "d", madeUpBundle, madeUpJoin).Encode(testPrefix)
	if !errors.Is(err, joinstring.ErrInvalid) ||
		strings.Contains(err.Error(), madeUpJoin) {
		t.Fatalf("made a string that doesn't read: %v", err)
	}
}

// A bundle can read alone and still nest too deep in the string. No part of a
// string comes beside that error.
func TestJoinStringTooDeep(t *testing.T) {
	t.Parallel()

	const levels = 9999 // With the bundle's own object, the encoder's limit.

	bundle := `{"keys":` + strings.Repeat("[", levels) + strings.Repeat("]", levels) + `}`

	text, err := made("https://example.com", "d", bundle, madeUpJoin).Encode(testPrefix)
	if text != "" || !errors.Is(err, joinstring.ErrInvalid) ||
		!strings.Contains(err.Error(), "nests too deep") {
		t.Fatalf("%d characters beside %v", len(text), err)
	}
}

// Whatever somebody pastes is refused without parts, or reads and makes a string
// with the same parts.
func FuzzParse(f *testing.F) {
	valid := pasted(document(validMembers()))

	f.Add(valid)
	f.Add(" " + valid + "\n")
	f.Add(testPrefix)
	f.Add(testPrefix + "+/+/")
	f.Add(pasted(`{"x":1,"x":2}`))
	f.Add(pasted(`null`))

	f.Fuzz(func(t *testing.T, text string) {
		read, err := joinstring.Parse(testPrefix, text)
		if err != nil {
			refusedWhole(t, read, err)

			return
		}

		sameAgain(t, read)
	})
}

// refusedWhole reports a refusal of another kind, or one that has parts.
func refusedWhole(t *testing.T, read joinstring.JoinString, err error) {
	t.Helper()

	if !errors.Is(err, joinstring.ErrInvalid) || read.Address != "" ||
		read.TrustDomain != "" || read.TrustBundle != nil || read.JoinToken.Reveal() != "" {
		t.Fatalf("a refusal with parts, or of another kind: %v", err)
	}
}

// sameAgain makes a string from what was read, and reads the same parts from it.
func sameAgain(t *testing.T, read joinstring.JoinString) {
	t.Helper()

	text, err := read.Encode(testPrefix)
	if err != nil {
		t.Fatalf("a string that reads can't be made: %v", err)
	}

	again, err := joinstring.Parse(testPrefix, text)
	if err != nil || again.Address != read.Address || again.TrustDomain != read.TrustDomain ||
		again.JoinToken.Reveal() != read.JoinToken.Reveal() {
		t.Fatalf("the made string has other parts: %v", err)
	}

	sent, got := read.TrustBundle.Clone(), again.TrustBundle.Clone()

	err = errors.Join(sent.Canonicalize(), got.Canonicalize())
	if err != nil || !bytes.Equal(sent, got) {
		t.Fatalf("the made string has another bundle: %v", err)
	}
}

// The string's parts print as [secret] in each form, and Encode alone gives them out.
func TestJoinStringMasks(t *testing.T) {
	t.Parallel()

	text, err := validJoinString().Encode(testPrefix)
	if err != nil {
		t.Fatal(err)
	}

	read, err := joinstring.Parse(testPrefix, text)
	if err != nil {
		t.Fatal(err)
	}

	const masked = "[secret]"

	for _, verb := range verbs() {
		for _, value := range []any{read, &read, read.JoinToken} {
			printed := fmt.Sprintf(verb, value)
			if printed != masked && printed != "&"+masked {
				t.Errorf("%s printed %s", verb, printed)
			}
		}
	}

	encoded, err := json.Marshal([]any{read, &read, read.JoinToken})
	if err != nil || string(encoded) != `["`+masked+`","`+masked+`","`+masked+`"]` {
		t.Errorf("JSON is %s, %v", encoded, err)
	}

	checkNothingShows(t, text, read)
}

// verbs are those of fmt, without %p and %T, which call no method of a value.
func verbs() []string {
	return []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%x", "%X", "%c", "%t", "%f"}
}

// checkNothingShows looks for the string and its token in what holds them.
func checkNothingShows(t *testing.T, text string, read joinstring.JoinString) {
	t.Helper()

	held := struct {
		Read   joinstring.JoinString
		hidden joinstring.JoinString
	}{read, read}

	var printed bytes.Buffer

	for _, verb := range append(verbs(), "%p") {
		fmt.Fprintf(&printed, verb+"\n", read)
		fmt.Fprintf(&printed, verb+"\n", held)
		fmt.Fprintf(&printed, verb+"\n", []joinstring.JoinString{read})
	}

	slog.New(slog.NewJSONHandler(&printed, nil)).Info("made", "join", read, "held", held)
	slog.New(slog.NewTextHandler(&printed, nil)).Info("made", "join", &read, "held", held)

	for _, secret := range []string{text, text[9:40], madeUpJoin} {
		for _, form := range []string{
			secret, fmt.Sprintf("%x", secret), fmt.Sprintf("%X", secret),
			base64.StdEncoding.EncodeToString([]byte(secret)),
		} {
			if strings.Contains(printed.String(), form) {
				t.Errorf("a secret is in the output as %.12s…", form)
			}
		}
	}

	if read.String() != "[secret]" || read.JoinToken.String() != "[secret]" {
		t.Errorf("String() printed %q and %q", read.String(), read.JoinToken.String())
	}

	if !strings.Contains(printed.String(), "join=[secret]") {
		t.Errorf("not masked in the log")
	}
}
