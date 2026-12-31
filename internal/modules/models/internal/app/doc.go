// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package app has the use cases of LLM profiles and of model requests, and the interfaces
// that they call. It owns how a model request reaches its provider and how the answer comes
// back, and keeps the values of the profiles' secrets in memory.
package app
