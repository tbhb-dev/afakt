// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
)

const (
	profilesPath = "/api/v1/llm-profiles"
	// The server's maxView is 35 seconds, and its write deadline is 5 seconds later. The
	// client waits 5 more, so that it never gives up before the server.
	viewLimit = 45 * time.Second
)

// LLMProfiles returns all LLM profiles, newest first. It loads no secret.
func (c *Client) LLMProfiles(ctx context.Context) ([]serverv1.LLMProfile, error) {
	var list serverv1.LLMProfileList

	ask := call{http.MethodGet, profilesPath, nil, shortLimit, maxList, false}
	err := c.do(ctx, ask, &list)

	return list.Profiles, err
}

// CreateLLMProfile saves a profile that pairs the LLM provider with the secret.
func (c *Client) CreateLLMProfile(
	ctx context.Context, provider, name, secretID string,
) (serverv1.LLMProfile, error) {
	var profile serverv1.LLMProfile

	//nolint:errchkjson // Text always encodes.
	body, _ := json.Marshal(serverv1.CreateLLMProfileRequest{
		Provider: provider, Name: name, SecretId: secretID,
	})
	ask := call{http.MethodPost, profilesPath, body, shortLimit, maxAnswer, true}
	err := c.do(ctx, ask, &profile)

	return profile, err
}

// ViewLLMProfile returns the profile with this ID, or with a name such as
// claude-code:primary. The server loads its secret, which can wait for a person.
func (c *Client) ViewLLMProfile(ctx context.Context, ref string) (serverv1.LLMProfile, error) {
	var profile serverv1.LLMProfile

	ask := call{
		http.MethodGet, profilesPath + "/" + url.PathEscape(ref), nil, viewLimit, maxAnswer, false,
	}
	err := c.do(ctx, ask, &profile)

	return profile, err
}
