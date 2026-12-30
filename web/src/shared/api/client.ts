// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import { createClient, RequestError, ResponseError } from '@afakt/sdk'
import { ApiError, answerError } from './error'

/** Makes the typed client of the server's API on the page's own origin. */
export function apiClient() {
  const client = createClient({ baseUrl: '' })
  client.use({
    onError({ error, request }) {
      if (error instanceof RequestError) {
        request.signal.throwIfAborted()
        return new ApiError(error.kind)
      }
      if (error instanceof ResponseError) return answerError(error.status, error.problem)
    },
  })
  return client
}
