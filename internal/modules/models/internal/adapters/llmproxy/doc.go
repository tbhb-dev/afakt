// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmproxy is the model proxy, which takes an agent's model requests in
// the supervisor. It holds the certificate authority for their TLS, and passes
// each request on to the server. The requests for a caller's extra hosts go to the
// caller's handlers.
package llmproxy
