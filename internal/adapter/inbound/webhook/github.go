// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"regexp"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

const maxPayload = 25 << 20

var commitID = regexp.MustCompile("^[a-f0-9]{40}$")

type push struct {
	Ref     string `json:"ref"`
	After   string `json:"after"`
	Deleted bool   `json:"deleted"`
	//nolint:tagliatelle // GitHub specifies snake_case repository fields.
	Repository struct {
		Name          string `json:"full_name"`
		DefaultBranch string `json:"default_branch"`
	} `json:"repository"`
}

func (p push) defaultPush() bool {
	return !p.Deleted && p.Repository.Name != "" && p.Repository.DefaultBranch != "" &&
		p.Ref == "refs/heads/"+p.Repository.DefaultBranch && commitID.MatchString(p.After)
}

// Handler logs each verified push to the default branch, as the server's intake.
func Handler(ctx context.Context, log *slog.Logger, key secret.Bytes) http.HandlerFunc {
	return GitHub(key, func(repo, commit string) {
		log.InfoContext(ctx, "push intake", "repository", repo, "commit", commit)
	})
}

// GitHub forwards verified default branch pushes to intake.
func GitHub(key secret.Bytes, intake func(repo, commit string)) http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		signature := req.Header.Get("X-Hub-Signature-256")

		signingKey := key.Reveal()
		if len(signingKey) == 0 || signature == "" {
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		body, err := io.ReadAll(http.MaxBytesReader(writer, req.Body, maxPayload))
		mac := hmac.New(sha256.New, signingKey)
		_, _ = mac.Write(body)

		expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if err != nil || !hmac.Equal([]byte(expected), []byte(signature)) {
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		var event push
		if req.Header.Get("X-Github-Event") != "push" || json.Unmarshal(body, &event) != nil ||
			!event.defaultPush() {
			writer.WriteHeader(http.StatusNoContent)

			return
		}

		intake(event.Repository.Name, event.After)
		writer.WriteHeader(http.StatusAccepted)
	}
}
