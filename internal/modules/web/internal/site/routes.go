// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package site

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/platform/webroutes"
)

var _ webroutes.Registry = (*Routes)(nil)

var (
	errNotListed = errors.New("the web UI's closed list doesn't have this route")
	errTaken     = errors.New("this route of the web UI has a handler")
	errClosed    = errors.New("the web UI has started, and takes no more routes")
	errNoHandler = errors.New("this route of the web UI got no handler")
)

// listed says whether pattern is on the closed list of the API's routes, which a browser can
// use without a sign-in. A new one needs its own security review. Each of them is a GET.
func listed(pattern string) bool {
	return slices.Contains([]string{
		"GET /api/v1/system/health",
		"GET /api/v1/system/version",
	}, pattern)
}

// Routes has the handlers of the routes on the closed list.
type Routes struct {
	lock     sync.RWMutex
	handlers map[string]http.Handler // By pattern.
	closed   bool
}

// NewRoutes returns a list on which no route has a handler yet.
func NewRoutes() *Routes {
	return &Routes{lock: sync.RWMutex{}, handlers: map[string]http.Handler{}, closed: false}
}

// Handle has handler answer pattern, which has to be on the closed list and without a
// handler. It takes none after Close.
func (r *Routes) Handle(pattern string, handler http.Handler) error {
	r.lock.Lock()
	defer r.lock.Unlock()

	var err error

	switch {
	case r.closed:
		err = errClosed
	case !listed(pattern):
		err = errNotListed
	case r.handlers[pattern] != nil:
		err = errTaken
	case handler == nil:
		err = errNoHandler
	default:
		r.handlers[pattern] = handler

		return nil
	}

	return fmt.Errorf("%q: %w", pattern, err)
}

// Close ends the registration of routes.
func (r *Routes) Close() {
	r.lock.Lock()
	defer r.lock.Unlock()

	r.closed = true
}

// route returns the handler of the listed route at path, or nil. It compares the whole path
// as it is, so nothing gets cleaned or redirected on the way to a handler.
func (r *Routes) route(path string) http.Handler {
	r.lock.RLock()
	defer r.lock.RUnlock()

	return r.handlers[http.MethodGet+" "+path]
}
