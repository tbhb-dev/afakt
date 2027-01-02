// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import type { Client } from 'openapi-fetch'
import openapiFetch from 'openapi-fetch'
import type { paths as SystemPaths } from './system/gen.js'
import type { paths as WorkersPaths } from './workers/gen.js'
import type { paths as WorkflowsPaths } from './workflows/gen.js'

const LIMIT_MS = 10_000

/** Where the server listens and, optionally, the Fetch implementation to use. */
export interface ClientOptions {
  readonly baseUrl: string
  readonly fetch?: typeof globalThis.fetch
}

/** A request whose complete answer did not arrive. */
export class RequestError extends Error {
  override readonly name = 'RequestError'

  constructor(
    readonly kind: 'unreachable' | 'unknown-result',
    cause: unknown,
  ) {
    super(kind === 'unknown-result' ? 'The result of the request is unknown.' : 'The server did not answer in full.', {
      cause,
    })
  }
}

/** An HTTP error or an answer that the server's contract does not describe. */
export class ResponseError extends Error {
  override readonly name = 'ResponseError'
  readonly status: number
  readonly headers: Headers

  constructor(
    response: Response,
    /** The parsed problem document, including extensions from the operation. */
    readonly problem?: unknown,
  ) {
    super(`The server returned an unsuccessful or invalid answer (HTTP ${String(response.status)}).`)
    this.status = response.status
    this.headers = response.headers
  }
}

function json(body: ArrayBuffer | null): unknown {
  if (body === null) return undefined
  try {
    const value: unknown = JSON.parse(new TextDecoder().decode(body))
    return value
  } catch {
    return undefined
  }
}

// Read the whole answer under the same deadline as its headers.
async function receive(request: Request, fetch: typeof globalThis.fetch, signal: AbortSignal) {
  const response = await fetch(request, { signal, redirect: 'error' })
  const body = response.body === null ? null : await response.arrayBuffer()
  return { response, body }
}

async function receiveRead(request: Request, fetch: typeof globalThis.fetch, signal: AbortSignal) {
  try {
    return await receive(request, fetch, signal)
  } catch {
    signal.throwIfAborted()
    return receive(request, fetch, signal)
  }
}

async function send(request: Request, fetch: typeof globalThis.fetch): Promise<Response> {
  request.signal.throwIfAborted()
  const signal = AbortSignal.any([request.signal, AbortSignal.timeout(LIMIT_MS)])
  const read = request.method === 'GET' || request.method === 'HEAD'
  let answer: Awaited<ReturnType<typeof receive>>
  try {
    answer = await (read ? receiveRead(request, fetch, signal) : receive(request, fetch, signal))
  } catch (cause) {
    if (read) request.signal.throwIfAborted()
    throw new RequestError(read ? 'unreachable' : 'unknown-result', cause)
  }

  const { response, body } = answer
  const mediaType = response.headers.get('content-type')?.split(';', 1)[0]?.trim().toLowerCase()
  if (mediaType === 'application/problem+json') throw new ResponseError(response, json(body))
  if (!response.ok) throw new ResponseError(response)
  if (request.method === 'HEAD' || response.status === 204) return response
  if (mediaType !== 'application/json' || json(body) === undefined) throw new ResponseError(response)
  return new Response(body, response)
}

/**
 * Creates the typed client for one server. Give each call its headers and signal in its options.
 * A read may retry a lost answer once within the deadline shared by both attempts.
 * Aborting a write in flight raises a `RequestError` with kind `unknown-result` because the server may have applied it.
 */
export function createClient({
  baseUrl,
  fetch = globalThis.fetch,
}: ClientOptions): Client<SystemPaths & WorkersPaths & WorkflowsPaths> {
  return openapiFetch({ baseUrl, fetch: (request) => send(request, fetch) })
}
