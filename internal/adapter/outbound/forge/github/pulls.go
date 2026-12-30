// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package github

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	port "go.tbhb.dev/afakt/internal/app/forge"
	"go.tbhb.dev/afakt/internal/domain/forge"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// GitHub's filters narrow a list to a pull or two, so more than one page means that they didn't.
const pageSize, maxPages = 20, 10

var _ port.Port = (*Client)(nil)

// pull is what afakt reads of GitHub's pull requests. Its field names match GitHub's without tags.
type pull struct {
	Number     int
	ID         int64
	State      string
	Head, Base struct {
		Ref, SHA string
		Repo     struct{ ID int64 }
	}
	User struct{ Login, Type string }
}

// between says whether p is open, from and into these branches of one repository. A fork's has another ID.
func (p *pull) between(want forge.NewPull) bool {
	return p.State == "open" && p.Head.Ref == want.Source && p.Base.Ref == want.Target &&
		p.Base.Repo.ID != 0 && p.Head.Repo.ID == p.Base.Repo.ID
}

// ours says whether the App itself opened p.
func (p *pull) ours(slug string) bool {
	return p.User.Login == slug+"[bot]" && p.User.Type == "Bot"
}

func (p *pull) answer(repo forge.Repository) forge.Pull {
	address := "https://github.com/" + repo.Owner + "/" + repo.Name + "/pull/"

	return forge.Pull{
		Number: p.Number,
		ID:     p.ID,
		URL:    address + strconv.Itoa(p.Number),
		Head:   p.Head.SHA,
	}
}

// OpenPull finds or opens the pull, with a token that can only write pull requests.
func (c *Client) OpenPull(
	ctx context.Context, app forge.App, repo forge.Repository, want forge.NewPull,
) (forge.Pull, error) {
	// With a colon, GitHub would take the branch of another owner's fork. Git has none in a branch's name.
	if strings.Contains(want.Source, ":") {
		return forge.Pull{}, &forge.Error{Kind: forge.Invalid}
	}

	token, err := c.Token(ctx, app, repo, map[string]string{"pull_requests": "write"})
	if err != nil {
		return forge.Pull{}, err
	}

	found, err := c.find(ctx, token, repo, want)
	if err != nil || found.Number != 0 {
		return found, err
	}

	wanted := map[string]string{"head": want.Source, "base": want.Target}
	wanted["title"], wanted["body"] = want.Title, want.Text
	body, unwritable := json.Marshal(wanted) // Strings always marshal.
	path := "/repos/" + repo.Owner + "/" + repo.Name + "/pulls"

	var made pull

	failed := cmp.Or(
		unwritable,
		c.call(ctx, "forge.github.open", token, http.MethodPost, path, body, &made),
	)
	if failed == nil && made.between(want) && made.ours(token.AppSlug) {
		return made.answer(repo), nil
	}

	// GitHub can have made the pull and lost the answer, or have one already. So look again, whatever went wrong.
	found, err = c.find(ctx, token, repo, want)
	if found.Number != 0 {
		return found, nil
	}

	return forge.Pull{}, errors.Join(
		cmp.Or(err, failed, error(&forge.Error{Kind: forge.Unavailable})),
	)
}

// find returns the App's own open pull of these branches, or none. Somebody else's is an error. Each pull is
// checked here, so nothing rests on GitHub's filters.
func (c *Client) find(
	ctx context.Context, token Token, repo forge.Repository, want forge.NewPull,
) (forge.Pull, error) {
	query := url.Values{
		"state": {"open"}, "base": {want.Target}, "head": {repo.Owner + ":" + want.Source},
		"per_page": {strconv.Itoa(pageSize)},
	}

	var blocked error

	for page := 1; page <= maxPages; page++ {
		query.Set("page", strconv.Itoa(page))

		var got []pull

		path := "/repos/" + repo.Owner + "/" + repo.Name + "/pulls?" + query.Encode()

		err := c.call(ctx, "forge.github.pulls", token, http.MethodGet, path, nil, &got)
		if err != nil {
			return forge.Pull{}, err
		}

		for _, one := range got {
			switch {
			case !one.between(want):
			case one.ours(token.AppSlug):
				return one.answer(repo), nil
			default:
				blocked = &forge.Error{Kind: forge.Blocked}
			}
		}

		if len(got) < pageSize {
			break
		}
	}

	return forge.Pull{}, blocked
}

// call sends one request as the installation. Each has a limit of its own, so a lost answer leaves time to look.
func (c *Client) call(
	ctx context.Context, operation string, token Token, method, path string, body []byte, out any,
) error {
	bearer, own := string(token.Value.Reveal()), map[int]forge.Kind{
		http.StatusForbidden: forge.NotAllowed, http.StatusNotFound: forge.NotFound,
		http.StatusConflict:            forge.NotFound, // An empty repository has no branch.
		http.StatusUnprocessableEntity: forge.Rejected,
	}
	options := faults.Options{
		Operation: operation,
		Subject:   "api.github.com",
		Limit:     callLimit,
		Tries:     1,
	}

	err := faults.Call(ctx, options, func(ctx context.Context) error {
		return c.send(ctx, method, path, bearer, body, out, own)
	})
	if err != nil {
		// A caller that gave up gets its own reason.
		return errors.Join(cmp.Or(ctx.Err(), err))
	}

	return nil
}
