// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
)

const (
	imagePullsPath = "/api/v1/image-pulls"
	// The server gives a download 30 minutes. The client waits 1 more, so that it
	// never gives up before the server.
	pullLimit = 31 * time.Minute
)

var sha256Digest = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// PullImage has the server download afakt's private image into this user's cache, and
// returns the signed digest. reference is a tag or a digest.
func (c *Client) PullImage(ctx context.Context, reference string) (string, error) {
	var answer serverv1.ImagePull

	body, err := json.Marshal(serverv1.NewImagePull{Reference: reference})
	if err != nil {
		return "", errors.Join(err)
	}

	ask := call{http.MethodPost, imagePullsPath, body, pullLimit, maxAnswer, false}

	err = c.do(ctx, ask, &answer)
	if err != nil {
		return "", err
	}

	// Only a digest has a colon, and the answer for one is that digest.
	if !sha256Digest.MatchString(answer.Digest) ||
		strings.Contains(reference, ":") && answer.Digest != reference {
		return "", coded("server-error", "The afakt server answered without the digest of the "+
			"image that this command asked for. The server's log can say why.")
	}

	return answer.Digest, nil
}
