// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"strings"
)

// errortype can't tell how this type is used otherwise.
var _ error = (*jsontext.SyntacticError)(nil)

// JoinString is what the string that an operator pastes has: where a worker joins,
// how it checks the server there, and the token that lets it in. All of it formats,
// logs and encodes as [secret]. Only [JoinString.Encode] makes the string.
type JoinString struct {
	Address     string // https://HOST or https://HOST:PORT.
	TrustDomain string
	// TrustBundle is the trust domain's bundle in SPIFFE's JSON format. Nothing
	// here reads more of it than that it's an object.
	TrustBundle jsontext.Value
	JoinToken   CredentialToken
}

// ErrInvalidJoinString means that a string can't be pasted to join a worker. Its
// reason names the part that's wrong, and never has any of the string.
const ErrInvalidJoinString Error = "invalid join string"

const (
	joinPrefix  = "afakt_wt_"
	maxJoinSize = 16 << 10 // 16KiB, of the string.
)

// The names of the parts, in the string's JSON.
const (
	addressPart     = "address"
	trustDomainPart = "trustDomain"
	trustBundlePart = "trustBundle"
	joinTokenPart   = "joinToken"
)

// An address has no user, path, query or fragment, and only ASCII, so that no
// character can disguise it where a person reads it.
var joinAddress = regexp.MustCompile(
	`^https://(\[[0-9A-Fa-f:.]+\]|[A-Za-z0-9._-]+)(:[0-9]{1,5})?$`,
)

// The characters that SPIFFE allows in a trust domain.
var trustDomainName = regexp.MustCompile(`^[a-z0-9._-]{1,255}$`)

// joinParts is the JSON in the string.
type joinParts struct {
	Address     string         `json:"address"`
	TrustDomain string         `json:"trustDomain"`
	TrustBundle jsontext.Value `json:"trustBundle"`
	JoinToken   string         `json:"joinToken"`
}

// Encode makes the string to paste. It's the only way to the token in text.
func (j JoinString) Encode() (string, error) {
	err := j.check()
	if err != nil {
		return "", err
	}

	// check reads the bundle alone. In the string's object it's one level deeper,
	// which can be too deep for the encoder.
	data, err := json.Marshal(joinParts{
		j.Address, j.TrustDomain, j.TrustBundle, j.JoinToken.Reveal(),
	})
	if err != nil {
		return "", badJoinString(trustBundlePart + " nests too deep")
	}

	text := joinPrefix + base64.RawURLEncoding.EncodeToString(data)
	if len(text) > maxJoinSize {
		return "", badJoinString("it's longer than 16 KiB")
	}

	return text, nil
}

// ParseJoinString reads a pasted string. White space around it is fine.
func ParseJoinString(text string) (JoinString, error) {
	var none JoinString

	parts, err := joinStringParts(strings.TrimSpace(text))
	if err != nil {
		return none, err
	}

	var address, domain, token string

	for _, part := range []struct {
		name string
		into *string
	}{{addressPart, &address}, {trustDomainPart, &domain}, {joinTokenPart, &token}} {
		if json.Unmarshal(parts[part.name], part.into) != nil {
			return none, badJoinString(part.name + " isn't text")
		}
	}

	read := JoinString{address, domain, parts[trustBundlePart], NewCredentialToken(token)}

	err = read.check()
	if err != nil {
		return none, err
	}

	return read, nil
}

// joinStringParts returns the four parts of a string, each there once. Errors of the
// decoders can quote the string, so none of them goes on.
func joinStringParts(text string) (map[string]jsontext.Value, error) {
	if len(text) > maxJoinSize {
		return nil, badJoinString("it's longer than 16 KiB")
	}

	encoded, prefixed := strings.CutPrefix(text, joinPrefix)
	if !prefixed {
		return nil, badJoinString("it doesn't start with " + joinPrefix)
	}

	data, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return nil, badJoinString("it isn't base64url without padding")
	}

	names := []string{addressPart, trustDomainPart, trustBundlePart, joinTokenPart}

	parts, err := joinStringObject(data, names)
	if err != nil {
		return nil, err
	}

	for _, name := range names {
		if _, there := parts[name]; !there {
			return nil, badJoinString("it has no " + name)
		}
	}

	if len(parts) > len(names) {
		return nil, badJoinString("it has a part that afakt doesn't know")
	}

	return parts, nil
}

// joinStringObject decodes the JSON. It names a part that's there twice only if
// it's one of names.
func joinStringObject(data []byte, names []string) (map[string]jsontext.Value, error) {
	var parts map[string]jsontext.Value

	err := json.Unmarshal(data, &parts)
	if err == nil {
		return parts, nil
	}

	syntax, ok := errors.AsType[*jsontext.SyntacticError](err)
	if ok && errors.Is(syntax.Err, jsontext.ErrDuplicateName) &&
		slices.Contains(names, syntax.JSONPointer.LastToken()) {
		return nil, badJoinString(syntax.JSONPointer.LastToken() + " is there twice")
	}

	return nil, badJoinString("it isn't a JSON object with each name once")
}

func badJoinString(reason string) error {
	return fmt.Errorf("%w: %s", ErrInvalidJoinString, reason)
}

// Format covers every verb of fmt.
func (JoinString) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, credentialMask) }

func (JoinString) String() string { return credentialMask }

// MarshalText also masks all of it in structured encodings.
func (JoinString) MarshalText() ([]byte, error) { return []byte(credentialMask), nil }

// LogValue implements slog.LogValuer.
func (JoinString) LogValue() slog.Value { return slog.StringValue(credentialMask) }

func (j JoinString) check() error {
	var bundle map[string]jsontext.Value

	switch {
	case !joinAddress.MatchString(j.Address):
		return badJoinString(addressPart + " isn't https://HOST or https://HOST:PORT")
	case !trustDomainName.MatchString(j.TrustDomain):
		return badJoinString(trustDomainPart + " isn't the name of a trust domain")
	case json.Unmarshal(j.TrustBundle, &bundle) != nil || len(bundle) == 0:
		return badJoinString(trustBundlePart + " isn't a trust bundle")
	case j.JoinToken.Reveal() == "":
		return badJoinString(joinTokenPart + " is empty")
	default:
		return nil
	}
}
