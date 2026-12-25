// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

func TestContainer(t *testing.T) {
	t.Parallel()

	checker, err := wirecheck.New(guestv1.Schemas)
	if err != nil {
		t.Fatal(err)
	}

	sum := "sha256:" + strings.Repeat("a", 64)
	env := []string{"A=b"}

	const bare = `{
		"args": ["sh"], "digest": "SUM", "disk": "image", "hold": false, "name": "main",
		"security": {"exec": {"landlock": "none"}, "main": {"landlock": "none"}},
		"stdin": false, "tty": false, "user": "1000:1000", "working_dir": "%s"}`

	for name, test := range map[string]struct {
		env     []string
		dir     string
		command []string
		want    string
	}{
		"a command": {env, "/work/../src/", []string{"sh", "-c", "<&>"}, `{
			"args": ["sh", "-c", "<&>"], "digest": "SUM", "disk": "image", "hold": false,
			"image_env": ["A=b"], "name": "main",
			"security": {"exec": {"landlock": "none"}, "main": {"landlock": "none"}},
			"stdin": false, "tty": false, "user": "1000:1000", "working_dir": "/src"}`},
		"no folder, no variables": {nil, "", []string{"sh"}, fmt.Sprintf(bare, "/workspace")},
		"the root folder":         {nil, "/", []string{"sh"}, fmt.Sprintf(bare, "/workspace")},
		"another root folder":     {nil, "//a/..", []string{"sh"}, fmt.Sprintf(bare, "/workspace")},
		"no command": {env, "/src", nil, `{
			"digest": "SUM", "disk": "image", "hold": true, "image_env": ["A=b"],
			"name": "main", "security": {"exec": {"landlock": "none"}},
			"stdin": false, "tty": false, "user": "1000:1000"}`},
	} {
		var image imagedisk.Image

		image.Digest, image.Env, image.WorkingDir = sum, test.env, test.dir

		want := jsontext.Value(strings.ReplaceAll(test.want, "SUM", sum))
		data, err := json.Marshal(image.Container(test.command))
		got := jsontext.Value(data)

		err = errors.Join(err, want.Canonicalize(), got.Canonicalize())
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: %v\n%s\n%s", name, err, got, want)
		}

		params, err := wirecheck.Decode[guestv1.ContainerCreateParams](
			checker, "ContainerCreateParams", got,
		)
		if err == nil {
			err = guestrules.ContainerCreate(params)
		}

		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A command that the guest would refuse never gets to a boot, also if only the
// image's settings make its request too large.
func TestCheckCreate(t *testing.T) {
	t.Parallel()

	const (
		secret, good = "hunter2", "<nil>"
		room         = 64<<10 - 400 // The rest is for the request around the word.
	)

	word := func(size int) []string { return []string{strings.Repeat("a", size)} }

	for name, test := range map[string]struct {
		command []string
		env     int // The bytes of the image's variables.
		entry   int // The bytes of its entry point.
		want    string
	}{
		"a dash":              {[]string{"-x"}, 0, 0, good},
		"4096 words":          {slices.Repeat(word(1), 4096), 0, 0, good},
		"room":                {word(room), 0, 0, good},
		"no room":             {word(room), 100, 0, "size limit"},
		"no room after entry": {[]string{secret + word(room - len(secret))[0]}, 0, 500, "size limit"},
		"zero":                {[]string{secret + "\x00"}, 0, 0, "a NUL in"},
		"not UTF-8":           {[]string{secret + "\xff"}, 0, 0, "UTF-8"},
	} {
		var image imagedisk.Image

		image.Digest = "sha256:" + strings.Repeat("a", 64)
		image.Env = []string{"A=" + strings.Repeat("b", test.env)}

		if test.entry > 0 {
			image.Entrypoint = word(test.entry)
		}

		create := image.Container(image.Command(test.command))
		text := fmt.Sprint(imagedisk.CheckCreate(create))
		if !strings.Contains(text, test.want) || strings.Contains(text, secret) {
			t.Errorf("%s: %s", name, text)
		}
	}
}

// Each configuration breaks one rule, and want is that rule's text.
func TestImageRefusesUnfitSettings(t *testing.T) {
	t.Parallel()

	const (
		zero, form = "a NUL in", ": pattern: "
		full       = 31<<10 - 2 // leaves no room for the rest of the request
	)

	type settings = ocispec.ImageConfig

	for name, test := range map[string]struct {
		want   string
		change func(*settings)
	}{
		"many words":     {"maxItems", func(c *settings) { c.Cmd = make([]string, 4096) }},
		"many variables": {"maxItems", func(c *settings) { c.Env = slices.Repeat(c.Env, 257) }},
		"a long folder": {"maxLength", func(c *settings) {
			c.WorkingDir = "/" + strings.Repeat("a", 4096)
		}},
		"a long user": {"too long", func(c *settings) { c.User = strings.Repeat("a", 256) }},
		"full": {"31744 bytes", func(c *settings) {
			c.Env[0] += strings.Repeat("a", full)
		}},
		"user, zero":     {"zero byte", func(c *settings) { c.User = "a\x00" }},
		"word, zero":     {zero, func(c *settings) { c.Cmd = []string{"\x00"} }},
		"variable, zero": {zero, func(c *settings) { c.Env = []string{"A=\x00"} }},
		"folder, zero":   {zero, func(c *settings) { c.WorkingDir = "/\x00" }},
		"no equals sign": {form, func(c *settings) { c.Env = []string{"A"} }},
		"no name":        {form, func(c *settings) { c.Env = []string{"=x"} }},
		"a folder":       {form, func(c *settings) { c.WorkingDir = "here" }},
		"a folder, no command": {form, func(c *settings) {
			c.Entrypoint, c.Cmd, c.WorkingDir = nil, nil, "here"
		}},
		"a dash": {"starts with -", func(c *settings) { c.Entrypoint = []string{"-x"} }},
	} {
		source, dir := layout(t.TempDir()), t.TempDir()
		source.index(t, source.image(t, "amd64", func(c *config, _ *manifest) {
			test.change(&c.Config)
		}, "a"))

		_, err := open(t, dir).Image(t.Context(), string(source), "amd64", "")

		got := left(t, dir)
		if err == nil || !strings.Contains(err.Error(), "can't be applied") ||
			!strings.Contains(err.Error(), test.want) || got != onlyLock {
			t.Errorf("%s: %v, and the folder has %q", name, err, got)
		}
	}
}

// The digest is the platform's manifest, also when an index inside an index leads to it.
func TestImageDigest(t *testing.T) {
	t.Parallel()

	source := layout(t.TempDir())
	want := source.image(t, "amd64", asIs, "a")

	var inner ocispec.Index

	inner.Manifests = []ocispec.Descriptor{source.image(t, "arm64", asIs, "a"), want}
	nested := source.put(t, ocispec.MediaTypeImageIndex, inner)
	inner.Manifests = []ocispec.Descriptor{nested}
	outer := source.put(t, ocispec.MediaTypeImageIndex, inner)
	source.index(t, outer)

	got, err := open(t, t.TempDir()).Image(t.Context(), string(source), "amd64", outer.Digest)
	if err != nil || got.Digest != want.Digest.String() {
		t.Errorf("%q, want %q: %v", got.Digest, want.Digest, err)
	}
}

// Docker resets an entry point with [""], so that counts as none.
func TestImageWithoutEntrypoint(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ entry, want []string }{
		"reset":          {[]string{""}, []string{"v"}},
		"one":            {[]string{"/e"}, []string{"/e", "v"}},
		"an empty word":  {[]string{"/e", ""}, []string{"/e", "", "v"}},
		"two empty ones": {[]string{"/e", "", ""}, []string{"/e", "", "", "v"}},
	} {
		source := layout(t.TempDir())
		source.index(t, source.image(t, "amd64", func(c *config, _ *manifest) {
			c.Config.Entrypoint, c.Config.Cmd = test.entry, []string{"v"}
		}, "a"))

		image, err := open(t, t.TempDir()).Image(t.Context(), string(source), "amd64", "")
		if err != nil || !slices.Equal(image.Command(nil), test.want) {
			t.Errorf("%s: %q, %v", name, image.Command(nil), err)
		}
	}
}
