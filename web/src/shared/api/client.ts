// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import createClient from 'openapi-fetch'
import { ApiError, answerError } from './error'
import type { paths } from './schema'

// The web listener ends an answer after 5 seconds, and the health checks can take 3 of them. A shorter limit
// would call a server unreachable that has one stuck check.
const LIMIT_MS = 10_000

// Whether the body of a good answer is what the answer says it is. The API sends JSON, raw bytes, or nothing.
function whole(status: number, type: string, body: string): boolean {
  if (status === 204 || type.startsWith('application/octet-stream')) return true
  if (!type.startsWith('application/json')) return false
  try {
    JSON.parse(body)
    return true
  } catch {
    return false
  }
}

// Reads the whole answer here, so that the time limit and the caller's signal cover the body too.
async function send(request: Request): Promise<Response> {
  const signal = AbortSignal.any([request.signal, AbortSignal.timeout(LIMIT_MS)])
  let answer: Response
  let body: ArrayBuffer
  try {
    answer = await fetch(request, { signal, redirect: 'error' })
    body = await answer.arrayBuffer()
  } catch {
    request.signal.throwIfAborted()
    throw new ApiError('unreachable')
  }
  const type = answer.headers.get('Content-Type') ?? ''
  const text = new TextDecoder().decode(body)
  if (!answer.ok || !whole(answer.status, type, text)) throw answerError(answer.status, type, text)
  return new Response(answer.status === 204 ? null : body, answer)
}

/** Makes the client of the server's API, on the page's own origin. A request that fails throws an `ApiError`. */
export function apiClient() {
  return createClient<paths>({ baseUrl: '', fetch: send })
}
