// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package site_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

// The page comes from the web app. It loads its files from here, and a browser may keep them.
func TestApp(t *testing.T) {
	t.Parallel()

	listener := listen(t)
	send := func(method, path string) *httptest.ResponseRecorder {
		return ask(t.Context(), listener, sent{method, path, host, nil, nil})
	}
	page := send(http.MethodGet, "/").Body.String()

	// The policy refuses a script or a style inside the page.
	if regexp.MustCompile(`<style|style=|<script[^>]*>[^<]`).MatchString(page) {
		t.Error("a script or a style inside the page:", page)
	}

	for ending, kind := range map[string]string{"js": "text/javascript", "css": "text/css"} {
		link := regexp.MustCompile(`"(/assets/[^"]*\.` + ending + `)"`).FindStringSubmatch(page)
		if link == nil {
			t.Fatalf("the page loads no %s: %s", kind, page)
		}

		answer := send(http.MethodGet, link[1])
		if answer.Code != http.StatusOK || answer.Body.Len() == 0 ||
			answer.Header().Get("Content-Type") != kind+"; charset=utf-8" ||
			answer.Header().Get("Cache-Control") != "max-age=31536000, immutable" {
			t.Errorf("%s: %d %v", link[1], answer.Code, answer.Header())
		}

		if code := send(http.MethodPost, link[1]).Code; code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: %d", link[1], code)
		}
	}
}
